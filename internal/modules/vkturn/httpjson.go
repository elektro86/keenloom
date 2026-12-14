package vkturn

import (
	"net/http"

	"github.com/nikpsov/keenloom/internal/httpx"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	httpx.WriteJSON(w, status, v)
}

func writeError(w http.ResponseWriter, status int, msg, code string) {
	httpx.WriteError(w, status, msg, code)
}
