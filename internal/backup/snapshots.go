package backup

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nikpsov/keenloom/internal/config"
)

var ErrSnapshotNotFound = errors.New("снапшот не найден")

const snapshotIndexFile = "index.json"

// CreateAutoSnapshot создаёт автоматический снимок перед обновлением и
// применяет политику ротации (хранятся ровно 2 последних снимка, Write-Before-Prune).
// Если includeBinaries == true и на диске свободно ≥ 40 МБ, в снимок включаются также программа keenloom и ядра компонентов.
func (m *Manager) CreateAutoSnapshot(kind string, updateMeta *UpdateMeta, includeBinaries bool) (SnapshotMeta, error) {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	if kind == "" {
		kind = KindPreUpdate
	}

	snapDir := m.paths.SnapshotsDir()
	if err := os.MkdirAll(snapDir, 0o700); err != nil {
		return SnapshotMeta{}, fmt.Errorf("mkdir snapshots: %w", err)
	}

	existing := m.loadSnapshotsLocked()

	// Дедупликация для CLI-хука prerm: если Web UI уже создал снимок менее 2 минут назад, не дублируем.
	if kind == KindPreUpdateCLI && len(existing) > 0 {
		newest := existing[0]
		if newest.Kind == KindPreUpdate && m.now().Sub(newest.CreatedAt) < CLIDedupeWindow {
			return newest, nil
		}
	}

	// Определяем набор секций с учётом настройки пользователя и свободного места на накопителе.
	var sectionIDs []string
	var snapNote string
	if !includeBinaries {
		sectionIDs = configOnlySectionIDs()
	} else if freeBytes, ok := m.diskFreeFn(snapDir); ok && freeBytes < MinFreeBytesForBinaries {
		sectionIDs = configOnlySectionIDs()
		snapNote = fmt.Sprintf("На накопителе меньше %d МБ свободного места (доступно %d МБ) — сохранены только настройки, без копии программы и ядер",
			MinFreeBytesForBinaries>>20, freeBytes>>20)
	}

	now := m.now()
	id := fmt.Sprintf("snap-%s-%s", now.Format("20060102-150405"), randomHex(3))
	filename := id + ".tar.gz"
	finalPath := filepath.Join(snapDir, filename)
	tmpPath := filepath.Join(snapDir, "."+filename+".tmp")

	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return SnapshotMeta{}, fmt.Errorf("create snapshot tmp: %w", err)
	}

	h := sha256.New()
	cw := &countingWriter{w: io.MultiWriter(f, h)}
	manifest, err := m.ExportToWriter(cw, sectionIDs, kind, updateMeta)
	if err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return SnapshotMeta{}, err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return SnapshotMeta{}, fmt.Errorf("fsync snapshot: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return SnapshotMeta{}, fmt.Errorf("close snapshot: %w", err)
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return SnapshotMeta{}, fmt.Errorf("rename snapshot: %w", err)
	}

	meta := SnapshotMeta{
		ID:               id,
		Filename:         filename,
		CreatedAt:        manifest.CreatedAt,
		Kind:             kind,
		FromVersion:      manifest.App.Version,
		FromCommit:       manifest.App.Commit,
		FromBranch:       manifest.App.Branch,
		SizeBytes:        cw.n,
		SHA256:           hex.EncodeToString(h.Sum(nil)),
		IncludesBinaries: manifestHasBinaries(manifest.Sections),
		Note:             snapNote,
		Sections:         manifest.Sections,
	}
	if updateMeta != nil {
		meta.TargetVersion = updateMeta.TargetVersion
		meta.TargetBranch = updateMeta.TargetBranch
	}

	updated := append([]SnapshotMeta{meta}, existing...)
	sortSnapshotsNewestFirst(updated)

	// Write-Before-Prune: удаляем самые старые снапшоты только ПОСЛЕ успешной записи нового.
	var toPrune []SnapshotMeta
	if len(updated) > SnapshotRetention {
		toPrune = append(toPrune, updated[SnapshotRetention:]...)
		updated = updated[:SnapshotRetention]
	}

	if err := m.saveSnapshotIndexLocked(updated); err != nil {
		return meta, fmt.Errorf("save snapshot index: %w", err)
	}
	for _, old := range toPrune {
		_ = os.Remove(filepath.Join(snapDir, old.Filename))
	}

	return meta, nil
}

// ListSnapshots возвращает список сохранённых авто-снапшотов (от новых к старым).
func (m *Manager) ListSnapshots() []SnapshotMeta {
	m.opMu.Lock()
	defer m.opMu.Unlock()
	list := m.loadSnapshotsLocked()
	if list == nil {
		return []SnapshotMeta{}
	}
	return list
}

// SnapshotPath безопасно находит путь к архиву снапшота по его ID.
func (m *Manager) SnapshotPath(id string) (string, SnapshotMeta, error) {
	id = strings.TrimSpace(id)
	if !isValidSnapshotID(id) {
		return "", SnapshotMeta{}, ErrSnapshotNotFound
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()

	for _, snap := range m.loadSnapshotsLocked() {
		if snap.ID == id {
			p := filepath.Join(m.paths.SnapshotsDir(), snap.Filename)
			if _, err := os.Stat(p); err != nil {
				return "", SnapshotMeta{}, ErrSnapshotNotFound
			}
			return p, snap, nil
		}
	}
	return "", SnapshotMeta{}, ErrSnapshotNotFound
}

// DeleteSnapshot удаляет выбранный снапшот с диска и обновляет индекс.
func (m *Manager) DeleteSnapshot(id string) error {
	id = strings.TrimSpace(id)
	if !isValidSnapshotID(id) {
		return ErrSnapshotNotFound
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()

	list := m.loadSnapshotsLocked()
	found := false
	next := make([]SnapshotMeta, 0, len(list))
	var filename string
	for _, s := range list {
		if s.ID == id {
			found = true
			filename = s.Filename
			continue
		}
		next = append(next, s)
	}
	if !found {
		return ErrSnapshotNotFound
	}
	_ = os.Remove(filepath.Join(m.paths.SnapshotsDir(), filename))
	return m.saveSnapshotIndexLocked(next)
}

func (m *Manager) snapshotIndexPath() string {
	return filepath.Join(m.paths.SnapshotsDir(), snapshotIndexFile)
}

// loadSnapshotsLocked загружает index.json и сверяет его с реальными .tar.gz файлами на диске.
// Если index.json отсутствует или устарел, метаданные восстанавливаются из manifest.json архивов.
func (m *Manager) loadSnapshotsLocked() []SnapshotMeta {
	snapDir := m.paths.SnapshotsDir()
	entries, err := os.ReadDir(snapDir)
	if err != nil {
		return nil
	}

	var indexed []SnapshotMeta
	_, _ = config.ReadJSONFile(m.snapshotIndexPath(), &indexed)
	byFile := make(map[string]SnapshotMeta, len(indexed))
	for _, s := range indexed {
		byFile[s.Filename] = s
	}

	var result []SnapshotMeta
	dirty := false

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, "snap-") || !strings.HasSuffix(name, ".tar.gz") {
			continue
		}
		fullPath := filepath.Join(snapDir, name)
		info, serr := e.Info()
		if serr != nil || !info.Mode().IsRegular() {
			continue
		}
		if cached, ok := byFile[name]; ok && cached.SizeBytes == info.Size() && cached.ID != "" {
			result = append(result, cached)
			continue
		}

		// Восстанавливаем запись из manifest.json архива.
		manifest, _, ierr := m.inspectArchiveFile(fullPath)
		if ierr != nil {
			continue
		}
		sum, size, herr := hashFileSHA256(fullPath)
		if herr != nil {
			continue
		}
		meta := SnapshotMeta{
			ID:               strings.TrimSuffix(name, ".tar.gz"),
			Filename:         name,
			CreatedAt:        manifest.CreatedAt,
			Kind:             manifest.Kind,
			FromVersion:      manifest.App.Version,
			FromCommit:       manifest.App.Commit,
			FromBranch:       manifest.App.Branch,
			SizeBytes:        size,
			SHA256:           sum,
			IncludesBinaries: manifestHasBinaries(manifest.Sections),
			Sections:         manifest.Sections,
		}
		if manifest.UpdateMeta != nil {
			meta.TargetVersion = manifest.UpdateMeta.TargetVersion
			meta.TargetBranch = manifest.UpdateMeta.TargetBranch
		}
		result = append(result, meta)
		dirty = true
	}

	sortSnapshotsNewestFirst(result)
	if len(result) != len(indexed) {
		dirty = true
	}
	if dirty {
		_ = m.saveSnapshotIndexLocked(result)
	}
	return result
}

func (m *Manager) saveSnapshotIndexLocked(list []SnapshotMeta) error {
	if list == nil {
		list = []SnapshotMeta{}
	}
	return config.WriteJSONAtomic(m.snapshotIndexPath(), list, 0o600)
}

func sortSnapshotsNewestFirst(list []SnapshotMeta) {
	sort.Slice(list, func(i, j int) bool {
		if !list[i].CreatedAt.Equal(list[j].CreatedAt) {
			return list[i].CreatedAt.After(list[j].CreatedAt)
		}
		return list[i].ID > list[j].ID
	})
}

func manifestHasBinaries(sections []SectionInfo) bool {
	for _, s := range sections {
		if s.ID == SectionBinary || s.ID == SectionCores {
			return true
		}
	}
	return false
}

func isValidSnapshotID(id string) bool {
	if !strings.HasPrefix(id, "snap-") || len(id) > 80 {
		return false
	}
	for _, r := range id {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_'
		if !ok {
			return false
		}
	}
	return true
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}
