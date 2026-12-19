package api

import "net/http"

func (h *SystemHandlers) Recording(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodPost {
		switch r.PathValue("action") {
		case "start":
			if !h.recorder.Start(h.sampler) {
				writeError(w, 409, "Сначала остановите сбор и очистите предыдущий отчёт.", "RECORDING_EXISTS")
				return
			}
		case "stop":
			h.recorder.Stop()
		case "clear":
			if !h.recorder.Clear() {
				writeError(w, 409, "Сначала остановите сбор данных.", "RECORDING_ACTIVE")
				return
			}
		default:
			http.NotFound(w, r)
			return
		}
	}
	download := r.Pattern == "GET /api/system/recording/report"
	report := h.recorder.Report(download)
	if download {
		if report.Started == 0 {
			writeError(w, 404, "Отчёт ещё не создан.", "NO_REPORT")
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="keenloom-resources.json"`)
	}
	writeJSON(w, http.StatusOK, report)
}
