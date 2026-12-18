package vkturn

import (
	"errors"
	"net/http"

	"github.com/nikpsov/keenloom/internal/config"
	"github.com/nikpsov/keenloom/internal/cores"
	"github.com/nikpsov/keenloom/internal/httpx"
	"github.com/nikpsov/keenloom/internal/version"
)

type coreHandlers struct {
	mgr      *cores.Manager
	settings *config.SettingsStore
	publish  func(event string, payload any)
}

func newCoreHandlers(mgr *cores.Manager, settings *config.SettingsStore, publish func(string, any)) *coreHandlers {
	return &coreHandlers{mgr: mgr, settings: settings, publish: publish}
}

func isAllowedEngine(eng string) bool {
	for _, a := range moduleArtifacts {
		if a == eng {
			return true
		}
	}
	return false
}

func (h *coreHandlers) List(w http.ResponseWriter, _ *http.Request) {
	if h.mgr == nil {
		writeJSON(w, http.StatusOK, []cores.CoreStatus{})
		return
	}
	writeJSON(w, http.StatusOK, h.mgr.ListStatusFor(moduleArtifacts))
}

func (h *coreHandlers) Refresh(w http.ResponseWriter, r *http.Request) {
	if h.mgr == nil || h.settings == nil {
		writeError(w, http.StatusServiceUnavailable, "менеджер ядер не инициализирован", "UNAVAILABLE")
		return
	}
	primary, fallback, _ := h.settings.Get().EffectiveCoresManifestURL(version.Branch, version.Version)
	if _, _, err := h.mgr.RefreshManifestWithFallback(r.Context(), primary, fallback); err != nil {
		writeError(w, http.StatusBadGateway, err.Error(), "MANIFEST_ERROR")
		return
	}
	writeJSON(w, http.StatusOK, h.mgr.ListStatusFor(moduleArtifacts))
}

func (h *coreHandlers) Install(w http.ResponseWriter, r *http.Request) {
	eng := r.PathValue("engine")
	if !isAllowedEngine(eng) {
		writeError(w, http.StatusBadRequest, "неизвестное ядро VK TURN: "+eng, "BAD_ENGINE")
		return
	}
	meta, err := h.mgr.InstallRoles(r.Context(), eng, r.URL.Query().Get("role"), func(pct int) {
		if h.publish != nil {
			h.publish("core.progress", map[string]any{"engine": eng, "percent": pct})
		}
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), "INSTALL_ERROR")
		return
	}
	writeJSON(w, http.StatusOK, meta)
}

const maxCoreUploadBytes = 64 << 20

func (h *coreHandlers) Upload(w http.ResponseWriter, r *http.Request) {
	eng := r.PathValue("engine")
	if !isAllowedEngine(eng) {
		writeError(w, http.StatusBadRequest, "неизвестное ядро VK TURN: "+eng, "BAD_ENGINE")
		return
	}
	filePart, err := httpx.ReadMultipartFilePart(w, r, "file", maxCoreUploadBytes)
	if err != nil {
		msg := "ожидается multipart файл .tar.gz"
		if errors.Is(err, httpx.ErrMissingFilePart) {
			msg = "поле file обязательно"
		}
		writeError(w, http.StatusBadRequest, msg, "BAD_UPLOAD")
		return
	}
	defer filePart.Close()

	meta, err := h.mgr.InstallFromTarGz(eng, "manual-upload", "", "", filePart)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), "UPLOAD_ERROR")
		return
	}
	writeJSON(w, http.StatusOK, meta)
}

func (h *coreHandlers) Delete(w http.ResponseWriter, r *http.Request) {
	eng := r.PathValue("engine")
	if !isAllowedEngine(eng) {
		writeError(w, http.StatusBadRequest, "неизвестное ядро VK TURN: "+eng, "BAD_ENGINE")
		return
	}
	if err := h.mgr.DeleteRole(eng, r.URL.Query().Get("role")); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), "DELETE_ERROR")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}
