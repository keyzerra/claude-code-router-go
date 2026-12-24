package llm

import (
	"context"
	"iter"
	"testing"

	"github.com/keyzerra/claude-code-router-go/internal/domain/message"
	"github.com/keyzerra/claude-code-router-go/internal/domain/provider"
)

type fakeClient struct{ called string }

func (f *fakeClient) Complete(context.Context, provider.Provider, string, *message.Request) (*message.Response, error) {
	f.called = "complete"
	return &message.Response{}, nil
}

func (f *fakeClient) Stream(context.Context, provider.Provider, string, *message.Request) iter.Seq2[message.StreamEvent, error] {
	f.called = "stream"
	return func(func(message.StreamEvent, error) bool) {}
}

func TestRegistryDispatchesByFormat(t *testing.T) {
	fc := &fakeClient{}
	r := NewRegistry().Register(provider.FormatOpenAI, fc)
	p := provider.Provider{Name: "p", Format: provider.FormatOpenAI}

	if _, err := r.Complete(context.Background(), p, "m", nil); err != nil || fc.called != "complete" {
		t.Fatalf("Complete tidak diteruskan: %v %s", err, fc.called)
	}
	for range r.Stream(context.Background(), p, "m", nil) {
	}
	if fc.called != "stream" {
		t.Fatal("Stream tidak diteruskan")
	}
}

func TestRegistryUnknownFormat(t *testing.T) {
	r := NewRegistry()
	p := provider.Provider{Name: "g", Format: "gemini"}
	if _, err := r.Complete(context.Background(), p, "m", nil); err == nil {
		t.Fatal("format belum didukung harus error")
	}
	for _, err := range r.Stream(context.Background(), p, "m", nil) {
		if err == nil {
			t.Fatal("format belum didukung harus error")
		}
	}
}
