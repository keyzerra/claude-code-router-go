package http

import (
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// apiKeyAuth memeriksa kunci akses: bila APIKEY diisi, setiap permintaan wajib
// membawa key yang sama lewat header x-api-key atau Authorization: Bearer.
// Bila APIKEY kosong, hanya halaman dari localhost yang boleh (CORS),
// sama seperti kode asli.
func apiKeyAuth(s port.ServerSettings, next http.Handler) http.Handler {
	port := strconv.Itoa(s.Port)
	allowedOrigins := map[string]bool{
		"http://127.0.0.1:" + port: true,
		"http://localhost:" + port: true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/health" {
			next.ServeHTTP(w, r)
			return
		}
		if s.APIKey == "" {
			origin := r.Header.Get("Origin")
			if origin != "" && !allowedOrigins[origin] {
				writeErrorBody(w, http.StatusForbidden, errTypePermission, "origin tidak diizinkan")
				return
			}
			if origin != "" {
				w.Header().Set("Access-Control-Allow-Origin", origin)
			}
			next.ServeHTTP(w, r)
			return
		}
		key := requestKey(r)
		if key == "" {
			writeErrorBody(w, http.StatusUnauthorized, errTypeAuthentication, "API key tidak ada")
			return
		}
		if subtle.ConstantTimeCompare([]byte(key), []byte(s.APIKey)) != 1 {
			writeErrorBody(w, http.StatusUnauthorized, errTypeAuthentication, "API key salah")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func requestKey(r *http.Request) string {
	if key := r.Header.Get("x-api-key"); key != "" {
		return key
	}
	auth := r.Header.Get("Authorization")
	if token, ok := strings.CutPrefix(auth, "Bearer "); ok {
		return strings.TrimSpace(token)
	}
	return auth
}

// statusRecorder mencatat status HTTP untuk log, tanpa merusak streaming.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Flush diteruskan agar SSE tetap bekerja di balik middleware.
func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func requestLogger(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Info("http", "method", r.Method, "path", r.URL.Path, "status", rec.status, "duration", time.Since(start).Round(time.Millisecond))
	})
}
