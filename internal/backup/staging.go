package backup

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var (
	ErrStagingNotFound = errors.New("загруженный бэкап не найден или истёк срок его хранения — загрузите файл повторно")
)

func (m *Manager) resolveStagingDir() string {
	if m.stagingDir != "" {
		return m.stagingDir
	}
	return filepath.Join(os.TempDir(), "keenloom-backup-stage")
}

// StageAndInspect потоково сохраняет загруженный архив во временный файл, валидирует его
// и возвращает одноразовый stagingToken + метаданные для модалки выбора секций.
func (m *Manager) StageAndInspect(r io.Reader) (InspectResult, error) {
	m.cleanupExpiredStaged()

	stageDir := m.resolveStagingDir()
	if err := os.MkdirAll(stageDir, 0o700); err != nil {
		return InspectResult{}, fmt.Errorf("mkdir staging: %w", err)
	}

	token := randomHex(16)
	dstPath := filepath.Join(stageDir, token+".tar.gz")

	f, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return InspectResult{}, fmt.Errorf("create staging file: %w", err)
	}

	written, err := io.Copy(f, io.LimitReader(r, MaxArchiveBytes+1))
	closeErr := f.Close()
	if err != nil {
		_ = os.Remove(dstPath)
		return InspectResult{}, fmt.Errorf("чтение загруженного файла: %w", err)
	}
	if closeErr != nil {
		_ = os.Remove(dstPath)
		return InspectResult{}, closeErr
	}
	if written == 0 {
		_ = os.Remove(dstPath)
		return InspectResult{}, errors.New("загружен пустой файл")
	}
	if written > MaxArchiveBytes {
		_ = os.Remove(dstPath)
		return InspectResult{}, fmt.Errorf("размер файла бэкапа превышает лимит %d МБ", MaxArchiveBytes>>20)
	}

	manifest, warnings, err := m.inspectArchiveFile(dstPath)
	if err != nil {
		_ = os.Remove(dstPath)
		return InspectResult{}, err
	}

	m.stageMu.Lock()
	// Ограничиваем число одновременно хранящихся в /tmp staged-файлов (максимум 4), чтобы не копить мусор.
	if len(m.staged) >= 4 {
		var oldestKey string
		var oldestExp = m.now().Add(24 * time.Hour)
		for k, v := range m.staged {
			if v.expiresAt.Before(oldestExp) {
				oldestExp = v.expiresAt
				oldestKey = k
			}
		}
		if oldestKey != "" {
			_ = os.Remove(m.staged[oldestKey].path)
			delete(m.staged, oldestKey)
		}
	}
	m.staged[token] = stagedArchive{
		path:      dstPath,
		manifest:  manifest,
		expiresAt: m.now().Add(StagingTTL),
	}
	m.stageMu.Unlock()

	return InspectResult{
		StagingToken: token,
		Manifest:     manifest,
		Sections:     manifest.Sections,
		Warnings:     warnings,
	}, nil
}

func (m *Manager) takeStagedArchive(token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", ErrStagingNotFound
	}
	m.cleanupExpiredStaged()

	m.stageMu.Lock()
	entry, ok := m.staged[token]
	if ok {
		delete(m.staged, token)
	}
	m.stageMu.Unlock()

	if !ok || m.now().After(entry.expiresAt) {
		if ok {
			_ = os.Remove(entry.path)
		}
		return "", ErrStagingNotFound
	}
	return entry.path, nil
}

func (m *Manager) cleanupExpiredStaged() {
	now := m.now()
	m.stageMu.Lock()
	for k, v := range m.staged {
		if now.After(v.expiresAt) {
			_ = os.Remove(v.path)
			delete(m.staged, k)
		}
	}
	m.stageMu.Unlock()
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
