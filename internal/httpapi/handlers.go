package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"
)

type Handler struct {
	logger *slog.Logger
}

func NewHandler(logger *slog.Logger) *Handler {
	return &Handler{
		logger: logger,
	}
}

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"time":   time.Now().UTC().Format(time.RFC3339),
	})
}

func (h *Handler) ParseLog(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotImplemented, "parser is not implemented yet")
}

func (h *Handler) GetTopology(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotImplemented, "topology endpoint is not implemented yet")
}

func (h *Handler) GetNode(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotImplemented, "node endpoint is not implemented yet")
}

func (h *Handler) GetPorts(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotImplemented, "ports endpoint is not implemented yet")
}

func (h *Handler) GetLog(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotImplemented, "log endpoint is not implemented yet")
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(payload); err != nil {
		slog.Default().Error("json response encode failed", slog.Any("error", err))
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{
		"error": message,
	})
}
