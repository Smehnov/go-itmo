package handler

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

func requestLoggingMiddleware(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			response := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(response, r)
			logger.Info("request", "method", r.Method, "path", r.URL.Path, "status", response.Status(),
				"duration", time.Since(start).String(), "request_id", middleware.GetReqID(r.Context()))
		})
	}
}

func recoveryMiddleware(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if value := recover(); value != nil {
					logger.Error("panic", "error", value, "request_id", middleware.GetReqID(r.Context()))
					writeJSON(w, http.StatusInternalServerError, internalError)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
