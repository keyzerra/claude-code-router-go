// Package http adalah adapter masuk: menerima permintaan HTTP dari client
// (Claude Code) dan meneruskannya ke port.MessageService.
package http

import (
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// maxBodyBytes membatasi ukuran body permintaan (gambar base64 bisa besar).
const maxBodyBytes = 64 << 20

// NewServer menyiapkan http.Server dengan semua route dan middleware.
func NewServer(settings port.ServerSettings, svc port.MessageService, log *slog.Logger) *http.Server {
	if log == nil {
		log = slog.Default()
	}
	h := &handler{svc: svc, log: log}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", h.health)
	mux.HandleFunc("GET /health", h.health)
	mux.HandleFunc("POST /v1/messages", h.messages)
	mux.HandleFunc("POST /v1/messages/count_tokens", h.countTokens)

	var root http.Handler = mux
	root = apiKeyAuth(settings, root)
	root = requestLogger(log, root)

	return &http.Server{
		Addr:              net.JoinHostPort(settings.Host, strconv.Itoa(settings.Port)),
		Handler:           root,
		ReadHeaderTimeout: 30 * time.Second,
	}
}
