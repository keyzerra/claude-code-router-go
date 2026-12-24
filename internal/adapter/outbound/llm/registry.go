// Package llm menyediakan adapter LLMClient yang memilih klien
// berdasarkan format API provider.
package llm

import (
	"context"
	"fmt"
	"iter"

	"github.com/keyzerra/claude-code-router-go/internal/domain/message"
	"github.com/keyzerra/claude-code-router-go/internal/domain/provider"
	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// Registry meneruskan panggilan ke klien yang sesuai dengan Provider.Format.
// Menambah format baru (misalnya Gemini) cukup dengan Register.
type Registry struct {
	clients map[provider.Format]port.LLMClient
}

var _ port.LLMClient = (*Registry)(nil)

// NewRegistry membuat registry kosong.
func NewRegistry() *Registry {
	return &Registry{clients: map[provider.Format]port.LLMClient{}}
}

// Register mendaftarkan klien untuk sebuah format.
func (r *Registry) Register(f provider.Format, c port.LLMClient) *Registry {
	r.clients[f] = c
	return r
}

func (r *Registry) client(p provider.Provider) (port.LLMClient, error) {
	c, ok := r.clients[p.Format]
	if !ok {
		return nil, fmt.Errorf("format %q milik provider %s belum didukung", p.Format, p.Name)
	}
	return c, nil
}

// Complete meneruskan permintaan non-streaming.
func (r *Registry) Complete(ctx context.Context, p provider.Provider, model string, req *message.Request) (*message.Response, error) {
	c, err := r.client(p)
	if err != nil {
		return nil, err
	}
	return c.Complete(ctx, p, model, req)
}

// Stream meneruskan permintaan streaming.
func (r *Registry) Stream(ctx context.Context, p provider.Provider, model string, req *message.Request) iter.Seq2[message.StreamEvent, error] {
	c, err := r.client(p)
	if err != nil {
		return func(yield func(message.StreamEvent, error) bool) { yield(message.StreamEvent{}, err) }
	}
	return c.Stream(ctx, p, model, req)
}
