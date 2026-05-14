package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/tupitsin88/LogsParser/internal/parser"
	"github.com/tupitsin88/LogsParser/internal/storage"
)

type Handler struct {
	logger *slog.Logger
	parse  parseService
}

type parseService struct {
	db      *sql.DB
	dataDir string
}

type parseRequest struct {
	Path string `json:"path"`
}

func NewHandler(logger *slog.Logger, db *sql.DB, dataDir string) *Handler {
	handler := &Handler{
		logger: logger,
	}
	handler.parse.db = db
	handler.parse.dataDir = dataDir
	return handler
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
	requestPath, err := readParsePath(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	logPath, err := h.resolveLogPath(requestPath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	logID, err := storage.CreateLog(r.Context(), h.parse.db, logPath)
	if err != nil {
		h.logger.Error("create log failed", slog.Any("error", err))
		writeError(w, http.StatusInternalServerError, "create log failed")
		return
	}
	result, err := parser.ParseDir(r.Context(), logPath)
	if err != nil {
		h.logger.Error("parse log failed", slog.Int64("log_id", logID), slog.Any("error", err))
		if markErr := h.markLogFailed(logID, err.Error()); markErr != nil {
			h.logger.Error("mark log failed", slog.Int64("log_id", logID), slog.Any("error", markErr))
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := storage.SaveParsedData(r.Context(), h.parse.db, logID, result.Nodes, result.Ports, result.NodeInfos); err != nil {
		h.logger.Error("save parsed data failed", slog.Int64("log_id", logID), slog.Any("error", err))
		if markErr := h.markLogFailed(logID, err.Error()); markErr != nil {
			h.logger.Error("mark log failed", slog.Int64("log_id", logID), slog.Any("error", markErr))
		}
		writeError(w, http.StatusInternalServerError, "save parsed data failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"log_id": logID,
	})
}

func readParsePath(r *http.Request) (string, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1024))
	if err != nil {
		return "", errors.New("read request body failed")
	}
	text := strings.TrimSpace(string(body))
	if text == "" {
		return "", errors.New("path is required")
	}
	if strings.HasPrefix(text, "{") {
		var request parseRequest
		if err := json.Unmarshal(body, &request); err != nil {
			return "", errors.New("invalid request body")
		}
		return request.Path, nil
	}
	return text, nil
}

func (h *Handler) markLogFailed(logID int64, message string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return storage.MarkLogFailed(ctx, h.parse.db, logID, message)
}

func (h *Handler) resolveLogPath(path string) (string, error) {
	path = filepath.Clean(strings.TrimSpace(path))
	if path == "." {
		return "", errors.New("path is required")
	}
	dataDir := filepath.Clean(h.parse.dataDir)
	dataDirName := filepath.Base(dataDir)
	if path == dataDirName {
		path = "."
	}
	if strings.HasPrefix(path, dataDirName+string(filepath.Separator)) {
		path = strings.TrimPrefix(path, dataDirName+string(filepath.Separator))
	}
	if filepath.IsAbs(path) {
		rel, err := filepath.Rel(dataDir, path)
		if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
			return "", errors.New("path must be inside data directory")
		}
		return path, nil
	}
	if path == ".." || strings.HasPrefix(path, "../") {
		return "", errors.New("path must be inside data directory")
	}
	return filepath.Join(dataDir, path), nil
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
