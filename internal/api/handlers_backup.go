package api

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/nikpsov/keenloom/internal/backup"
	"github.com/nikpsov/keenloom/internal/httpx"
)

func (h *SystemHandlers) BackupSections(w http.ResponseWriter, _ *http.Request) {
	if h.backups == nil {
		writeError(w, http.StatusServiceUnavailable, "подсистема бэкапов не инициализирована", "UNAVAILABLE")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sections": h.backups.DescribeSections(),
	})
}

func (h *SystemHandlers) BackupExport(w http.ResponseWriter, r *http.Request) {
	if h.backups == nil {
		writeError(w, http.StatusServiceUnavailable, "подсистема бэкапов не инициализирована", "UNAVAILABLE")
		return
	}
	var req struct {
		Sections []string `json:"sections"`
	}
	if r.Body != nil {
		if err := httpx.DecodeJSON(w, r, &req, 64*1024); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "некорректный JSON-запрос: "+err.Error(), "INVALID_REQUEST")
			return
		}
	}

	tmp, err := os.CreateTemp("", "keenloom-export-*.tar.gz")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), "EXPORT_FAILED")
		return
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}()

	manifest, err := h.backups.ExportToWriter(tmp, req.Sections, backup.KindManual, nil)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), "EXPORT_FAILED")
		return
	}
	info, err := tmp.Stat()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), "EXPORT_FAILED")
		return
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), "EXPORT_FAILED")
		return
	}

	filename := fmt.Sprintf("keenloom-backup-%s.tar.gz", manifest.CreatedAt.Local().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, tmp)
}

func (h *SystemHandlers) BackupInspect(w http.ResponseWriter, r *http.Request) {
	if h.backups == nil {
		writeError(w, http.StatusServiceUnavailable, "подсистема бэкапов не инициализирована", "UNAVAILABLE")
		return
	}
	part, err := httpx.ReadMultipartFilePart(w, r, "file", backup.MaxArchiveBytes+64*1024)
	if err != nil {
		if errors.Is(err, httpx.ErrMissingFilePart) {
			writeError(w, http.StatusBadRequest, "не передан файл бэкапа (поле file)", "MISSING_FILE")
			return
		}
		writeError(w, http.StatusBadRequest, "ошибка загрузки файла: "+err.Error(), "UPLOAD_FAILED")
		return
	}
	defer part.Close()

	res, err := h.backups.StageAndInspect(part)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), "INVALID_BACKUP")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *SystemHandlers) BackupRestore(w http.ResponseWriter, r *http.Request) {
	if h.backups == nil {
		writeError(w, http.StatusServiceUnavailable, "подсистема бэкапов не инициализирована", "UNAVAILABLE")
		return
	}
	var req struct {
		StagingToken string   `json:"stagingToken"`
		SnapshotID   string   `json:"snapshotId"`
		Sections     []string `json:"sections"`
	}
	if err := httpx.DecodeJSON(w, r, &req, 64*1024); err != nil {
		writeError(w, http.StatusBadRequest, "некорректный JSON-запрос: "+err.Error(), "INVALID_REQUEST")
		return
	}

	req.StagingToken = strings.TrimSpace(req.StagingToken)
	req.SnapshotID = strings.TrimSpace(req.SnapshotID)
	if (req.StagingToken == "" && req.SnapshotID == "") || (req.StagingToken != "" && req.SnapshotID != "") {
		writeError(w, http.StatusBadRequest, "укажите либо stagingToken, либо snapshotId", "INVALID_REQUEST")
		return
	}

	var (
		res backup.RestoreResult
		err error
	)
	if req.SnapshotID != "" {
		res, err = h.backups.RestoreFromSnapshot(r.Context(), req.SnapshotID, req.Sections)
	} else {
		res, err = h.backups.RestoreFromStaging(r.Context(), req.StagingToken, req.Sections)
	}
	if err != nil {
		status := http.StatusBadRequest
		code := "RESTORE_FAILED"
		if errors.Is(err, backup.ErrSnapshotNotFound) || errors.Is(err, backup.ErrStagingNotFound) {
			status = http.StatusNotFound
			code = "NOT_FOUND"
		}
		writeError(w, status, err.Error(), code)
		return
	}

	// Запускаем detached перезапуск службы S99keenloom, чтобы все in-memory сторы и модули
	// чисто перечитали восстановленные файлы с flash.
	const initScript = "/opt/etc/init.d/S99keenloom"
	if _, statErr := os.Stat(initScript); statErr == nil {
		cmd := exec.Command("/bin/sh", "-c", "sleep 1; "+initScript+" restart </dev/null >/dev/null 2>&1 &")
		if startErr := cmd.Start(); startErr == nil {
			res.AutoRestarted = true
			go func() { _ = cmd.Wait() }()
		}
	} else {
		res.Message = "бэкап применён — перезапустите процесс keenloom вручную (режим разработки)"
	}

	writeJSON(w, http.StatusOK, res)
}

func (h *SystemHandlers) ListSnapshots(w http.ResponseWriter, _ *http.Request) {
	if h.backups == nil {
		writeError(w, http.StatusServiceUnavailable, "подсистема бэкапов не инициализирована", "UNAVAILABLE")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"snapshots": h.backups.ListSnapshots(),
		"retention": backup.SnapshotRetention,
	})
}

func (h *SystemHandlers) DownloadSnapshot(w http.ResponseWriter, r *http.Request) {
	if h.backups == nil {
		writeError(w, http.StatusServiceUnavailable, "подсистема бэкапов не инициализирована", "UNAVAILABLE")
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	path, meta, err := h.backups.SnapshotPath(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error(), "NOT_FOUND")
		return
	}
	f, err := os.Open(path)
	if err != nil {
		writeError(w, http.StatusNotFound, "файл снапшота не найден", "NOT_FOUND")
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), "READ_FAILED")
		return
	}

	filename := meta.Filename
	if filename == "" {
		filename = fmt.Sprintf("keenloom-snapshot-%s.tar.gz", time.Now().Format("20060102-150405"))
	}
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)
}

func (h *SystemHandlers) DeleteSnapshot(w http.ResponseWriter, r *http.Request) {
	if h.backups == nil {
		writeError(w, http.StatusServiceUnavailable, "подсистема бэкапов не инициализирована", "UNAVAILABLE")
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if err := h.backups.DeleteSnapshot(id); err != nil {
		if errors.Is(err, backup.ErrSnapshotNotFound) {
			writeError(w, http.StatusNotFound, err.Error(), "NOT_FOUND")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error(), "DELETE_FAILED")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}
