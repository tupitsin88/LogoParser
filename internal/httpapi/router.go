package httpapi

import (
	"log/slog"
	"net/http"
	"time"
)

func NewRouter(handler *Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", handler.Health)
	mux.HandleFunc("POST /api/v1/parse/", handler.ParseLog)
	mux.HandleFunc("GET /api/v1/topology/{log_id}", handler.GetTopology)
	mux.HandleFunc("GET /api/v1/node/{node_guid}", handler.GetNode)
	mux.HandleFunc("GET /api/v1/port/{node_guid}", handler.GetPorts)
	mux.HandleFunc("GET /api/v1/log/{log_id}", handler.GetLog)
	return handler.requestLogger(mux)
}

func (h *Handler) requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedAt := time.Now()
		recorder := &statusRecorder{
			ResponseWriter: w,
			statusCode:     http.StatusOK,
		}

		next.ServeHTTP(recorder, r)
		h.logger.Info(
			"http request",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", recorder.statusCode),
			slog.Duration("duration", time.Since(startedAt)),
		)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	statusCode int
	written    bool
}

func (r *statusRecorder) WriteHeader(statusCode int) {
	if r.written {
		return
	}
	r.statusCode = statusCode
	r.written = true
	r.ResponseWriter.WriteHeader(statusCode)
}
