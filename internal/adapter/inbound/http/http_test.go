package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"iter"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/keyzerra/claude-code-router-go/internal/domain/message"
	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
	"github.com/keyzerra/claude-code-router-go/internal/domain/provider"
	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// fakeService menggantikan application: adapter HTTP diuji tanpa domain/provider.
type fakeService struct {
	got    *message.Request
	resp   *message.Response
	events []message.StreamEvent
	err    error // dikirim sebelum event pertama
	midErr error // dikirim setelah semua event
}

func (f *fakeService) Handle(_ context.Context, r *message.Request) (*message.Response, error) {
	f.got = r
	return f.resp, f.err
}

func (f *fakeService) Stream(_ context.Context, r *message.Request) iter.Seq2[message.StreamEvent, error] {
	f.got = r
	return func(yield func(message.StreamEvent, error) bool) {
		if f.err != nil {
			yield(message.StreamEvent{}, f.err)
			return
		}
		for _, ev := range f.events {
			if !yield(ev, nil) {
				return
			}
		}
		if f.midErr != nil {
			yield(message.StreamEvent{}, f.midErr)
		}
	}
}

func (f *fakeService) CountTokens(context.Context, *message.Request) model.TokenCount { return 42 }

var _ port.MessageService = (*fakeService)(nil)

const body = `{"model":"claude-sonnet-4","max_tokens":10,"messages":[{"role":"user","content":"halo"}]}`

func newTestServer(apiKey string, svc port.MessageService) http.Handler {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewServer(port.ServerSettings{Host: "127.0.0.1", Port: 3456, APIKey: apiKey}, svc, quiet).Handler
}

func do(h http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func errorType(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var out struct {
		Type  string `json:"type"`
		Error struct {
			Type string `json:"type"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Type != "error" {
		t.Fatalf("body bukan error format Anthropic: %s", rec.Body)
	}
	return out.Error.Type
}

func TestHealthIsPublic(t *testing.T) {
	h := newTestServer("rahasia", &fakeService{})
	for _, path := range []string{"/", "/health"} {
		if rec := do(h, "GET", path, "", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ok"`) {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
}

func TestAPIKeyAuth(t *testing.T) {
	svc := &fakeService{resp: &message.Response{Type: "message"}}
	h := newTestServer("rahasia", svc)
	tests := []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{"tanpa key", nil, 401},
		{"key salah", map[string]string{"x-api-key": "salah"}, 401},
		{"x-api-key benar", map[string]string{"x-api-key": "rahasia"}, 200},
		{"bearer benar", map[string]string{"Authorization": "Bearer rahasia"}, 200},
		{"bearer salah", map[string]string{"Authorization": "Bearer salah"}, 401},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(h, "POST", "/v1/messages", body, tt.headers)
			if rec.Code != tt.want {
				t.Fatalf("ingin %d, dapat %d: %s", tt.want, rec.Code, rec.Body)
			}
			if tt.want == 401 && errorType(t, rec) != errTypeAuthentication {
				t.Fatal("tipe error harus authentication_error")
			}
		})
	}
}

func TestCORSWithoutAPIKey(t *testing.T) {
	h := newTestServer("", &fakeService{resp: &message.Response{}})
	if rec := do(h, "POST", "/v1/messages", body, map[string]string{"Origin": "https://situs-jahat.com"}); rec.Code != 403 {
		t.Fatalf("origin asing harus ditolak, dapat %d", rec.Code)
	}
	rec := do(h, "POST", "/v1/messages", body, map[string]string{"Origin": "http://localhost:3456"})
	if rec.Code != 200 || rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3456" {
		t.Fatalf("origin localhost harus diizinkan: %d %v", rec.Code, rec.Header())
	}
	if rec := do(h, "POST", "/v1/messages", body, nil); rec.Code != 200 {
		t.Fatalf("tanpa origin (CLI) harus diizinkan, dapat %d", rec.Code)
	}
}

func TestMessagesNonStream(t *testing.T) {
	svc := &fakeService{resp: &message.Response{ID: "msg_1", Type: "message", Content: []message.ContentBlock{{Type: "text", Text: "hai"}}}}
	rec := do(newTestServer("", svc), "POST", "/v1/messages", body, nil)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	if svc.got.Model != "claude-sonnet-4" || svc.got.Messages[0].Content[0].Text != "halo" {
		t.Fatalf("permintaan tidak diteruskan dengan benar: %+v", svc.got)
	}
	if !strings.Contains(rec.Body.String(), `"text":"hai"`) {
		t.Fatalf("balasan salah: %s", rec.Body)
	}
}

func TestMessagesStream(t *testing.T) {
	svc := &fakeService{events: []message.StreamEvent{
		{Type: message.EventMessageStart, Message: &message.Response{Content: []message.ContentBlock{}}},
		{Type: message.EventContentBlockDelta, Index: message.IntPtr(0), Delta: &message.Delta{Type: message.DeltaText, Text: "hai"}},
		{Type: message.EventMessageStop},
	}}
	rec := do(newTestServer("", svc), "POST", "/v1/messages", strings.Replace(body, `"max_tokens"`, `"stream":true,"max_tokens"`, 1), nil)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "text/event-stream" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	out := rec.Body.String()
	for _, want := range []string{
		"event: message_start\ndata: {\"type\":\"message_start\"",
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"text\":\"hai\",\"type\":\"text_delta\"}}\n\n",
		"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("tidak ada %q di\n%s", want, out)
		}
	}
}

func TestStreamErrorBeforeFirstEventIsHTTPError(t *testing.T) {
	svc := &fakeService{err: &port.ProviderError{Status: 401, Body: "key provider salah"}}
	rec := do(newTestServer("", svc), "POST", "/v1/messages", strings.Replace(body, `"max_tokens"`, `"stream":true,"max_tokens"`, 1), nil)
	if rec.Code != 401 || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("ingin JSON 401, dapat %d %v", rec.Code, rec.Header())
	}
}

func TestStreamErrorMidStreamIsErrorEvent(t *testing.T) {
	svc := &fakeService{events: []message.StreamEvent{{Type: message.EventMessageStart, Message: &message.Response{}}}, midErr: errors.New("koneksi putus")}
	rec := do(newTestServer("", svc), "POST", "/v1/messages", strings.Replace(body, `"max_tokens"`, `"stream":true,"max_tokens"`, 1), nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"api_error\",\"message\":\"koneksi putus\"}}") {
		t.Fatalf("ingin event error, dapat %d\n%s", rec.Code, rec.Body)
	}
}

func TestErrorMapping(t *testing.T) {
	tests := []struct {
		err      error
		status   int
		wantType string
	}{
		{message.ErrNoMessages, 400, errTypeInvalidRequest},
		{provider.ErrUnknownModel, 400, errTypeInvalidRequest},
		{&port.ProviderError{Status: 429}, 429, errTypeAPI},
		{&port.ProviderError{Status: 302}, 502, errTypeAPI},
		{context.DeadlineExceeded, 504, errTypeAPI},
		{errors.New("lain-lain"), 502, errTypeAPI},
	}
	for _, tt := range tests {
		rec := do(newTestServer("", &fakeService{err: tt.err}), "POST", "/v1/messages", body, nil)
		if rec.Code != tt.status || errorType(t, rec) != tt.wantType {
			t.Errorf("%v: ingin %d/%s, dapat %d %s", tt.err, tt.status, tt.wantType, rec.Code, rec.Body)
		}
	}
}

func TestBadJSON(t *testing.T) {
	rec := do(newTestServer("", &fakeService{}), "POST", "/v1/messages", `{bukan json`, nil)
	if rec.Code != 400 || errorType(t, rec) != errTypeInvalidRequest {
		t.Fatalf("ingin 400, dapat %d %s", rec.Code, rec.Body)
	}
}

func TestCountTokens(t *testing.T) {
	rec := do(newTestServer("", &fakeService{}), "POST", "/v1/messages/count_tokens", body, nil)
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"input_tokens":42}` {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestUnknownRouteAndMethod(t *testing.T) {
	h := newTestServer("", &fakeService{})
	if rec := do(h, "GET", "/tidak-ada", "", nil); rec.Code != 404 {
		t.Errorf("route tak dikenal harus 404, dapat %d", rec.Code)
	}
	if rec := do(h, "GET", "/v1/messages", "", nil); rec.Code != 405 {
		t.Errorf("GET /v1/messages harus 405, dapat %d", rec.Code)
	}
}
