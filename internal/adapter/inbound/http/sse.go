package http

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/keyzerra/claude-code-router-go/internal/domain/message"
)

// sseWriter menulis event dalam format Server-Sent Events:
//
//	event: content_block_delta
//	data: {"type":"content_block_delta",...}
type sseWriter struct {
	w       http.ResponseWriter
	flusher http.Flusher
}

func newSSEWriter(w http.ResponseWriter) (*sseWriter, bool) {
	f, ok := w.(http.Flusher)
	return &sseWriter{w: w, flusher: f}, ok
}

// begin menulis header SSE. Dipanggil tepat sebelum event pertama.
func (s *sseWriter) begin() {
	h := s.w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	s.w.WriteHeader(http.StatusOK)
}

func (s *sseWriter) send(ev message.StreamEvent) error {
	data, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", ev.Type, data); err != nil {
		return err
	}
	s.flusher.Flush()
	return nil
}
