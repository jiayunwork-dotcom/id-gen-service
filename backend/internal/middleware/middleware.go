package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/idgen/id-gen-service/internal/business"
	"github.com/idgen/id-gen-service/internal/monitor"
	customerr "github.com/idgen/id-gen-service/pkg/errors"
)

type ctxKey string

const (
	BizKeyCtxKey  ctxKey = "biz_key"
	IsAdminCtxKey ctxKey = "is_admin"
)

func JSONMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasSuffix(r.URL.Path, "/stream") {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
		}
		next.ServeHTTP(w, r)
	})
}

func CORSMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Expose-Headers", "Retry-After, X-RateLimit-Remaining")
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokenStr := ""
		authHeader := r.Header.Get("Authorization")
		if authHeader != "" {
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
				tokenStr = strings.TrimSpace(parts[1])
			}
		}

		if tokenStr == "" {
			tokenStr = r.URL.Query().Get("token")
		}

		if tokenStr == "" {
			writeError(w, http.StatusUnauthorized, customerr.ErrUnauthorized)
			return
		}
		bizKey, err := business.ValidateToken(tokenStr)
		if err != nil {
			if appErr, ok := err.(*customerr.AppError); ok {
				status := http.StatusUnauthorized
				if appErr.Code == customerr.CodeInternalError {
					status = http.StatusInternalServerError
				}
				writeError(w, status, appErr)
				return
			}
			writeError(w, http.StatusInternalServerError, customerr.ErrInternalError)
			return
		}

		isAdmin := bizKey == "_admin_internal"

		ctx := context.WithValue(r.Context(), BizKeyCtxKey, bizKey)
		ctx = context.WithValue(ctx, IsAdminCtxKey, isAdmin)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func AdminOnlyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		isAdmin, ok := r.Context().Value(IsAdminCtxKey).(bool)
		if !ok || !isAdmin {
			writeError(w, http.StatusForbidden, customerr.ErrForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type responseRecorder struct {
	http.ResponseWriter
	status int
}

func (r *responseRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *responseRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *responseRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func QPSMonitorMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &responseRecorder{ResponseWriter: w, status: http.StatusOK}

		paths := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
		bizKeyFromPath := ""
		if len(paths) >= 3 && (paths[1] == "id" || paths[1] == "batch") {
			bizKeyFromPath = paths[2]
		}

		next.ServeHTTP(rec, r)

		if rec.status == http.StatusOK && bizKeyFromPath != "" {
			if mon := monitor.Get(); mon != nil {
				mon.RecordQPS(bizKeyFromPath, 1)
			}
		}
		_ = start
	})
}

func writeError(w http.ResponseWriter, status int, err *customerr.AppError) {
	w.WriteHeader(status)
	resp := map[string]interface{}{
		"success": false,
		"code":    err.Code,
		"message": err.Message,
	}
	json.NewEncoder(w).Encode(resp)
}

func GetBizKeyFromCtx(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(BizKeyCtxKey).(string)
	return v, ok
}

func IsAdminFromCtx(ctx context.Context) bool {
	v, ok := ctx.Value(IsAdminCtxKey).(bool)
	return ok && v
}
