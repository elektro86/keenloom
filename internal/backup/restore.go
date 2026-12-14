package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// RestoreFromStaging применяет выбранные секции из ранее проверенного загруженного бэкапа.
func (m *Manager) RestoreFromStaging(ctx context.Context, token string, sectionIDs []string) (RestoreResult, error) {
	archivePath, err := m.takeStagedArchive(token)
	if err != nil {
		return RestoreResult{}, err
	}
	defer func() { _ = os.Remove(archivePath) }()
	return m.restoreFromArchive(ctx, archivePath, sectionIDs)
}

// RestoreFromSnapshot применяет выбранные секции из локального авто-снапшота по его ID.
func (m *Manager) RestoreFromSnapshot(ctx context.Context, snapshotID string, sectionIDs []string) (RestoreResult, error) {
	archivePath, _, err := m.SnapshotPath(snapshotID)
	if err != nil {
		return RestoreResult{}, err
	}
	return m.restoreFromArchive(ctx, archivePath, sectionIDs)
}

func (m *Manager) restoreFromArchive(ctx context.Context, archivePath string, sectionIDs []string) (RestoreResult, error) {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	manifest, _, err := m.inspectArchiveFile(archivePath)
	if err != nil {
		return RestoreResult{}, err
	}

	available := make(map[string]SectionInfo, len(manifest.Sections))
	for _, s := range manifest.Sections {
		available[s.ID] = s
	}

	selectedSet := make(map[string]bool)
	var selectedOrder []string
	if len(sectionIDs) == 0 {
		for _, s := range manifest.Sections {
			if s.IncompatibleReason != "" {
				continue
			}
			selectedSet[s.ID] = true
			selectedOrder = append(selectedOrder, s.ID)
		}
	} else {
		for _, raw := range sectionIDs {
			id := strings.TrimSpace(raw)
			if id == "" || selectedSet[id] {
				continue
			}
			sec, ok := available[id]
			if !ok {
				return RestoreResult{}, fmt.Errorf("секция %q отсутствует в этом архиве бэкапа", id)
			}
			if sec.IncompatibleReason != "" {
				return RestoreResult{}, fmt.Errorf("секция %q несовместима с текущим роутером: %s", sec.Label, sec.IncompatibleReason)
			}
			selectedSet[id] = true
			selectedOrder = append(selectedOrder, id)
		}
	}
	if len(selectedOrder) == 0 {
		return RestoreResult{}, errors.New("не выбрано ни одной секции для восстановления")
	}

	// Карта ожидаемых файлов из выбранных секций.
	wantFiles := make(map[string]FileEntry)
	for _, fe := range manifest.Files {
		if selectedSet[fe.SectionID] {
			wantFiles[fe.Path] = fe
		}
	}
	if len(wantFiles) == 0 {
		return RestoreResult{}, errors.New("в выбранных секциях архива нет файлов")
	}

	// 1. Распаковываем выбранные файлы во временную директорию и повторно сверяем SHA-256.
	extractDir, err := os.MkdirTemp("", "keenloom-restore-extract-*")
	if err != nil {
		return RestoreResult{}, fmt.Errorf("mkdir temp extract: %w", err)
	}
	defer func() { _ = os.RemoveAll(extractDir) }()

	if err := extractSelectedFiles(archivePath, extractDir, wantFiles); err != nil {
		return RestoreResult{}, err
	}

	// 2. Снимаем текущие файлы затрагиваемых секций в rollback-директорию на случай сбоя записи.
	rollbackDir, err := os.MkdirTemp("", "keenloom-restore-rollback-*")
	if err != nil {
		return RestoreResult{}, fmt.Errorf("mkdir temp rollback: %w", err)
	}
	defer func() { _ = os.RemoveAll(rollbackDir) }()

	prevListenPort := 0
	if m.env != nil {
		prevListenPort = m.env.CurrentListenPort()
	}

	var existingFiles []diskFile
	for _, secID := range selectedOrder {
		spec, ok := findSectionSpec(secID)
		if !ok {
			continue
		}
		existingFiles = append(existingFiles, m.collectSectionFiles(spec)...)
	}
	for _, df := range existingFiles {
		rbDst := filepath.Join(rollbackDir, filepath.FromSlash(df.relPath))
		if err := copyFileTo(df.absPath, rbDst, 0o600); err != nil {
			return RestoreResult{}, fmt.Errorf("подготовка отката (%s): %w", df.relPath, err)
		}
	}

	// 3. Останавливаем активные модули перед подменой файлов на диске.
	if m.beforeRestore != nil {
		m.beforeRestore(ctx)
	}

	applyErr := m.applyExtractedFiles(extractDir, selectedOrder, wantFiles, existingFiles)
	if applyErr != nil {
		// Откатываем все затронутые секции к исходному состоянию.
		m.rollbackFiles(rollbackDir, selectedOrder, existingFiles)
		return RestoreResult{}, fmt.Errorf("ошибка применения бэкапа (выполнен откат): %w", applyErr)
	}

	var warnings []string
	if selectedSet[SectionVKTurnInstances] && !selectedSet[SectionVKTurnAccounts] {
		warnings = append(warnings, "Восстановлены инстансы VK TURN без секции аккаунтов: если инстансы ссылаются на локальные аккаунты VK/MAX, проверьте их привязку после перезапуска.")
	}

	newListenPort := 0
	if selectedSet[SectionCore] {
		if raw, rerr := os.ReadFile(m.paths.SettingsFile()); rerr == nil {
			var s struct {
				ListenPort int `json:"listenPort"`
			}
			if json.Unmarshal(raw, &s) == nil && s.ListenPort > 0 && s.ListenPort != prevListenPort {
				newListenPort = s.ListenPort
			}
		}
	} else {
		// Проверим, включены ли восстановленные модули в текущем components.json.
		if raw, rerr := os.ReadFile(m.paths.ComponentsFile()); rerr == nil {
			var comps map[string]struct {
				Installed bool `json:"installed"`
				Enabled   bool `json:"enabled"`
			}
			if json.Unmarshal(raw, &comps) == nil {
				for _, secID := range selectedOrder {
					spec, ok := findSectionSpec(secID)
					if !ok || spec.ModuleID == "" {
						continue
					}
					rec := comps[spec.ModuleID]
					if !rec.Installed || !rec.Enabled {
						warnings = append(warnings, fmt.Sprintf(
							"Конфигурация модуля «%s» восстановлена, но сам компонент сейчас не активен — включите его во вкладке «Компоненты».",
							spec.ModuleID,
						))
					}
				}
			}
		}
	}

	return RestoreResult{
		Restored:         true,
		RestoredSections: selectedOrder,
		RestartRequired:  true,
		NewListenPort:    newListenPort,
		Warnings:         warnings,
		Message:          "бэкап применён, выполняется перезапуск службы keenloom",
	}, nil
}

func extractSelectedFiles(archivePath, extractDir string, wantFiles map[string]FileEntry) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	extractedCount := 0

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			continue
		}
		cleanName, err := validateTarEntryName(hdr.Name)
		if err != nil {
			return err
		}
		if !strings.HasPrefix(cleanName, "files/") {
			continue
		}
		relPath := strings.TrimPrefix(cleanName, "files/")
		fe, ok := wantFiles[relPath]
		if !ok {
			continue
		}

		dstPath := filepath.Join(extractDir, filepath.FromSlash(relPath))
		if err := os.MkdirAll(filepath.Dir(dstPath), 0o700); err != nil {
			return err
		}
		out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return err
		}
		h := sha256.New()
		n, cerr := io.Copy(io.MultiWriter(out, h), io.LimitReader(tr, fe.Size+1))
		closeErr := out.Close()
		if cerr != nil {
			return cerr
		}
		if closeErr != nil {
			return closeErr
		}
		if n != fe.Size {
			return fmt.Errorf("несовпадение размера при распаковке %s", relPath)
		}
		if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, fe.SHA256) {
			return fmt.Errorf("несовпадение SHA-256 при распаковке %s", relPath)
		}
		extractedCount++
	}

	if extractedCount != len(wantFiles) {
		return fmt.Errorf("распаковано %d из %d ожидаемых файлов", extractedCount, len(wantFiles))
	}
	return nil
}

func (m *Manager) applyExtractedFiles(extractDir string, selectedOrder []string, wantFiles map[string]FileEntry, existingFiles []diskFile) error {
	// Сначала удаляем старые файлы в восстанавливаемых секциях, которых нет в новом бэкапе
	// (например, устаревшие accounts/*.enc или старые state/<id>/*).
	for _, df := range existingFiles {
		if _, keep := wantFiles[df.relPath]; !keep {
			if err := os.Remove(df.absPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("remove stale %s: %w", df.relPath, err)
			}
		}
	}

	// Записываем все файлы из бэкапа атомарно и потоково (без чтения бинарников целиком в RAM).
	for relPath, fe := range wantFiles {
		srcPath := filepath.Join(extractDir, filepath.FromSlash(relPath))
		dstPath, err := m.resolveTargetPath(relPath)
		if err != nil {
			return err
		}
		mode := os.FileMode(normalizeFileMode(fe.Mode))
		if fe.SectionID == SectionBinary {
			mode = 0o755
		}
		if err := writeFileAtomicFromFile(srcPath, dstPath, mode); err != nil {
			return fmt.Errorf("write %s: %w", relPath, err)
		}
	}

	// Чистим пустые подкаталоги в state/accounts/cores, оставшиеся после удаления stale-файлов.
	for _, secID := range selectedOrder {
		if secID == SectionCores && m.coresDir != "" {
			removeEmptySubdirs(m.coresDir)
			continue
		}
		spec, ok := findSectionSpec(secID)
		if !ok {
			continue
		}
		for _, relDir := range spec.Dirs {
			absDir := filepath.Join(m.paths.DataDir, filepath.FromSlash(relDir))
			removeEmptySubdirs(absDir)
		}
	}
	return nil
}

func (m *Manager) rollbackFiles(rollbackDir string, selectedOrder []string, prevFiles []diskFile) {
	// Удаляем всё текущее в затронутых секциях и возвращаем файлы из rollbackDir.
	for _, secID := range selectedOrder {
		spec, ok := findSectionSpec(secID)
		if !ok {
			continue
		}
		for _, cur := range m.collectSectionFiles(spec) {
			_ = os.Remove(cur.absPath)
		}
	}
	for _, df := range prevFiles {
		src := filepath.Join(rollbackDir, filepath.FromSlash(df.relPath))
		mode := os.FileMode(normalizeFileMode(df.mode))
		if df.sectionID == SectionBinary {
			mode = 0o755
		}
		_ = writeFileAtomicFromFile(src, df.absPath, mode)
	}
}

// writeFileAtomicFromFile потоково копирует src -> временный файл рядом с dst -> fsync -> chmod -> rename.
// В Linux атомарный rename поверх работающего исполняемого файла не вызывает ETXTBSY и не буферизует файл в RAM.
func writeFileAtomicFromFile(src, dst string, mode os.FileMode) error {
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp, err := os.CreateTemp(dir, ".keenloom-restore-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := io.Copy(tmp, in); err != nil {
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func copyFileTo(src, dst string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, cerr := io.Copy(out, in)
	closeErr := out.Close()
	if cerr != nil {
		return cerr
	}
	return closeErr
}

func removeEmptySubdirs(root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sub := filepath.Join(root, e.Name())
		removeEmptySubdirs(sub)
		if subEntries, serr := os.ReadDir(sub); serr == nil && len(subEntries) == 0 {
			_ = os.Remove(sub)
		}
	}
}
