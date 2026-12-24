package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/keyzerra/claude-code-router-go/internal/domain/message"
	"github.com/keyzerra/claude-code-router-go/internal/port"
)

type handler struct {
	svc port.MessageService
	log *slog.Logger
}

func (h *handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "ccr-go"})
}

// messages menangani POST /v1/messages (format Anthropic Messages).
func (h *handler) messages(w http.ResponseWriter, r *http.Request) {
	req, ok := h.decode(w, r)
	if !ok {
		return
	}
	if req.Stream {
		h.stream(w, r, req)
		return
	}
	resp, err := h.svc.Handle(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// stream meneruskan event satu per satu sebagai Server-Sent Events.
// Error yang terjadi SEBELUM event pertama dikirim sebagai respons JSON
// biasa dengan status HTTP yang sesuai; setelahnya sebagai event "error".
func (h *handler) stream(w http.ResponseWriter, r *http.Request, req *message.Request) {
	sse, ok := newSSEWriter(w)
	if !ok {
		writeError(w, errors.New("server tidak mendukung streaming"))
		return
	}
	started := false
	for ev, err := range h.svc.Stream(r.Context(), req) {
		if err != nil {
			if !started {
				writeError(w, err)
				return
			}
			_, kind, msg := classify(err)
			_ = sse.send(message.StreamEvent{Type: message.EventError, Error: &message.ErrorBody{Type: kind, Message: msg}})
			return
		}
		if !started {
			sse.begin()
			started = true
		}
		if err := sse.send(ev); err != nil {
			h.log.Debug("client menutup koneksi stream", "error", err)
			return
		}
	}
}

// countTokens menangani POST /v1/messages/count_tokens.
func (h *handler) countTokens(w http.ResponseWriter, r *http.Request) {
	req, ok := h.decode(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"input_tokens": int(h.svc.CountTokens(r.Context(), req))})
}

func (h *handler) decode(w http.ResponseWriter, r *http.Request) (*message.Request, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var req message.Request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, fmt.Errorf("%w: %v", errBadRequest, err))
		return nil, false
	}
	return &req, true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
