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
	"strconv"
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
	result, err := parser.ParsePath(r.Context(), logPath)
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
	logID, err := parseID(r.PathValue("log_id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid log id")
		return
	}
	topology, err := storage.GetTopology(r.Context(), h.parse.db, logID)
	if err != nil {
		h.logger.Error("get topology failed", slog.Int64("log_id", logID), slog.Any("error", err))
		writeStorageError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, topology)
}

func (h *Handler) GetNode(w http.ResponseWriter, r *http.Request) {
	nodeGUID := strings.TrimSpace(r.PathValue("node_guid"))
	if nodeGUID == "" {
		writeError(w, http.StatusBadRequest, "node guid is required")
		return
	}
	node, err := storage.GetNode(r.Context(), h.parse.db, nodeGUID)
	if err != nil {
		h.logger.Error("get node failed", slog.String("node_guid", nodeGUID), slog.Any("error", err))
		writeStorageError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, node)
}

func (h *Handler) GetPorts(w http.ResponseWriter, r *http.Request) {
	nodeGUID := strings.TrimSpace(r.PathValue("node_guid"))
	if nodeGUID == "" {
		writeError(w, http.StatusBadRequest, "node guid is required")
		return
	}
	ports, err := storage.GetPortsByNode(r.Context(), h.parse.db, nodeGUID)
	if err != nil {
		h.logger.Error("get ports failed", slog.String("node_guid", nodeGUID), slog.Any("error", err))
		writeStorageError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ports)
}

func (h *Handler) GetLog(w http.ResponseWriter, r *http.Request) {
	logID, err := parseID(r.PathValue("log_id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid log id")
		return
	}
	log, err := storage.GetLog(r.Context(), h.parse.db, logID)
	if err != nil {
		h.logger.Error("get log failed", slog.Int64("log_id", logID), slog.Any("error", err))
		writeStorageError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, log)
}

func parseID(value string) (int64, error) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, err
	}
	if id <= 0 {
		return 0, errors.New("id must be positive")
	}
	return id, nil
}

func writeStorageError(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	writeError(w, http.StatusInternalServerError, "internal error")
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
