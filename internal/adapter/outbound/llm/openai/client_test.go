package openai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/keyzerra/claude-code-router-go/internal/domain/message"
	"github.com/keyzerra/claude-code-router-go/internal/domain/provider"
	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// providerAt membuat Provider yang mengarah ke server tiruan.
func providerAt(t *testing.T, url string) provider.Provider {
	t.Helper()
	p, err := provider.NewProvider("tiruan", url, "sk-uji", []string{"m"}, "")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func simpleReq() *message.Request {
	return &message.Request{Model: "claude", Messages: []message.Message{{Role: "user", Content: message.Content{{Type: message.BlockText, Text: "halo"}}}}}
}

func TestCompleteSendsOpenAIRequest(t *testing.T) {
	var gotAuth, gotType string
	var gotBody chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotType = r.Header.Get("Authorization"), r.Header.Get("Content-Type")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = io.WriteString(w, `{"id":"c1","choices":[{"message":{"content":"hai"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":1}}`)
	}))
	defer srv.Close()

	resp, err := NewClient(srv.Client()).Complete(context.Background(), providerAt(t, srv.URL), "m", simpleReq())
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer sk-uji" || gotType != "application/json" {
		t.Fatalf("header salah: %q %q", gotAuth, gotType)
	}
	if gotBody.Model != "m" || gotBody.Stream {
		t.Fatalf("body salah: %+v", gotBody)
	}
	if resp.Content[0].Text != "hai" || resp.Usage.InputTokens != 3 {
		t.Fatalf("balasan salah: %+v", resp)
	}
}

func TestCompleteProviderErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"error":"kebanyakan request"}`)
	}))
	defer srv.Close()

	_, err := NewClient(nil).Complete(context.Background(), providerAt(t, srv.URL), "m", simpleReq())
	var perr *port.ProviderError
	if !errors.As(err, &perr) || perr.Status != 429 || perr.Provider != "tiruan" {
		t.Fatalf("ingin ProviderError 429, dapat %v", err)
	}
}

func TestCompleteInvalidJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `bukan json`)
	}))
	defer srv.Close()
	if _, err := NewClient(nil).Complete(context.Background(), providerAt(t, srv.URL), "m", simpleReq()); err == nil {
		t.Fatal("balasan rusak harus error")
	}
}

func TestCompleteUnreachableProvider(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // server dimatikan: koneksi akan ditolak
	if _, err := NewClient(nil).Complete(context.Background(), providerAt(t, url), "m", simpleReq()); err == nil {
		t.Fatal("provider yang mati harus error")
	}
}

func TestStreamEndToEnd(t *testing.T) {
	var gotAccept string
	var gotBody chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAccept = r.Header.Get("Accept")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"hai\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()

	var types []string
	for ev, err := range NewClient(nil).Stream(context.Background(), providerAt(t, srv.URL), "m", simpleReq()) {
		if err != nil {
			t.Fatal(err)
		}
		types = append(types, ev.Type)
	}
	if gotAccept != "text/event-stream" || !gotBody.Stream {
		t.Fatalf("permintaan stream salah: accept=%q stream=%v", gotAccept, gotBody.Stream)
	}
	if len(types) != 6 || types[0] != message.EventMessageStart || types[5] != message.EventMessageStop {
		t.Fatalf("event salah: %v", types)
	}
}

func TestStreamProviderError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	for _, err := range NewClient(nil).Stream(context.Background(), providerAt(t, srv.URL), "m", simpleReq()) {
		var perr *port.ProviderError
		if !errors.As(err, &perr) || perr.Status != 401 {
			t.Fatalf("ingin ProviderError 401, dapat %v", err)
		}
		return
	}
	t.Fatal("harus ada error")
}

func TestContextCancelStopsRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Body harus dibaca habis dulu: baru setelah itu server Go memantau
		// koneksi dan membatalkan r.Context() saat client memutus.
		_, _ = io.Copy(io.Discard, r.Body)
		select { // provider lambat: tidak membalas sampai client menyerah
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := NewClient(nil).Complete(ctx, providerAt(t, srv.URL), "m", simpleReq())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ingin DeadlineExceeded, dapat %v", err)
	}
}
