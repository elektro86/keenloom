package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/nikpsov/keenloom/internal/config"
)

func (h *SystemHandlers) ListUpdateBranches(w http.ResponseWriter, r *http.Request) {
	if h.updater == nil {
		writeError(w, http.StatusServiceUnavailable, "updater не инициализирован", "UNAVAILABLE")
		return
	}
	cfg := h.settings.Get()
	branches, err := h.updater.ListBranches(r.Context(), cfg.GitHubRepo)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error(), "BRANCHES_FETCH_FAILED")
		return
	}
	activeBranch := strings.TrimSpace(cfg.UpdateBranch)
	if activeBranch == "" {
		activeBranch = "main"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"repo":         cfg.GitHubRepo,
		"activeBranch": activeBranch,
		"branches":     branches,
	})
}

func (h *SystemHandlers) CheckUpdate(w http.ResponseWriter, r *http.Request) {
	if h.updater == nil {
		writeError(w, http.StatusServiceUnavailable, "updater не инициализирован", "UNAVAILABLE")
		return
	}
	cfg := h.settings.Get()
	branch := strings.TrimSpace(r.URL.Query().Get("branch"))
	if branch == "" {
		branch = cfg.UpdateBranch
	}
	cacheKey := branch
	if cacheKey == "" {
		cacheKey = "main"
	}
	useCache := r.URL.Query().Get("cached") == "1" || r.URL.Query().Get("cached") == "true"
	if useCache {
		h.cacheMu.Lock()
		if entry, ok := h.updateCache[cacheKey]; ok && time.Since(entry.fetchedAt) < time.Hour {
			h.cacheMu.Unlock()
			writeJSON(w, http.StatusOK, entry.info)
			return
		}
		h.cacheMu.Unlock()
	}

	info, err := h.updater.CheckBranch(r.Context(), cfg.FeedURL, cfg.GitHubRepo, branch)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error(), "UPDATE_CHECK_FAILED")
		return
	}
	h.cacheMu.Lock()
	if h.updateCache == nil {
		h.updateCache = make(map[string]cachedUpdateCheck)
	}
	if len(h.updateCache) >= 8 {
		for k, v := range h.updateCache {
			if time.Since(v.fetchedAt) >= 3*time.Minute {
				delete(h.updateCache, k)
			}
		}
		if len(h.updateCache) >= 8 {
			clear(h.updateCache)
		}
	}
	h.updateCache[cacheKey] = cachedUpdateCheck{info: info, fetchedAt: time.Now()}
	if !useCache && h.changelogCache != nil {
		delete(h.changelogCache, cacheKey)
	}
	h.cacheMu.Unlock()
	writeJSON(w, http.StatusOK, info)
}

func (h *SystemHandlers) UpdateChangelog(w http.ResponseWriter, r *http.Request) {
	if h.updater == nil {
		writeError(w, http.StatusServiceUnavailable, "updater не инициализирован", "UNAVAILABLE")
		return
	}
	cfg := h.settings.Get()
	branch := strings.TrimSpace(r.URL.Query().Get("branch"))
	if branch == "" {
		branch = strings.TrimSpace(cfg.UpdateBranch)
	}
	if branch == "" {
		branch = "main"
	}
	h.cacheMu.Lock()
	if entry, ok := h.changelogCache[branch]; ok && time.Since(entry.fetchedAt) < 3*time.Minute {
		h.cacheMu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"branch":   branch,
			"markdown": entry.markdown,
		})
		return
	}
	h.cacheMu.Unlock()

	md, err := h.updater.FetchChangelog(r.Context(), cfg.GitHubRepo, branch)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error(), "CHANGELOG_FETCH_FAILED")
		return
	}
	h.cacheMu.Lock()
	if h.changelogCache == nil {
		h.changelogCache = make(map[string]cachedChangelog)
	}
	if len(h.changelogCache) >= 8 {
		for k, v := range h.changelogCache {
			if time.Since(v.fetchedAt) >= 3*time.Minute {
				delete(h.changelogCache, k)
			}
		}
		if len(h.changelogCache) >= 8 {
			clear(h.changelogCache)
		}
	}
	h.changelogCache[branch] = cachedChangelog{markdown: md, fetchedAt: time.Now()}
	h.cacheMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"branch":   branch,
		"markdown": md,
	})
}

func (h *SystemHandlers) ApplyUpdate(w http.ResponseWriter, r *http.Request) {
	if h.updater == nil {
		writeError(w, http.StatusServiceUnavailable, "updater не инициализирован", "UNAVAILABLE")
		return
	}
	var req struct {
		Branch     string `json:"branch"`
		Force      bool   `json:"force"`
		SaveBranch *bool  `json:"saveBranch"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req)
	}

	cfg := h.settings.Get()
	branch := strings.TrimSpace(req.Branch)
	if branch == "" {
		branch = cfg.UpdateBranch
	}

	info, err := h.updater.CheckBranch(r.Context(), cfg.FeedURL, cfg.GitHubRepo, branch)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error(), "UPDATE_CHECK_FAILED")
		return
	}

	wantSave := req.SaveBranch == nil || *req.SaveBranch
	if wantSave && req.Branch != "" {
		norm := branch
		if norm == "main" {
			norm = ""
		}
		if norm != cfg.UpdateBranch {
			if updated, uerr := h.settings.Update(func(s *config.Settings) {
				s.UpdateBranch = norm
			}); uerr == nil {
				h.sse.Publish("settings.updated", updated)
			}
		}
	}

	if !info.UpdateAvailable && !req.Force {
		writeJSON(w, http.StatusOK, map[string]any{"updated": false, "message": "установлена актуальная версия"})
		return
	}
	if err := h.updater.DownloadAndApply(r.Context(), info); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), "UPDATE_APPLY_FAILED")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"updated": true,
		"version": info.LatestVersion,
		"branch":  info.Branch,
		"message": "обновление запущено, панель перезапустится через несколько секунд",
	})
}
