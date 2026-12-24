// Package application berisi use case: mengatur alur kerja dengan
// memanggil domain dan port, tanpa mengetahui teknologi di baliknya.
package application

import (
	"context"
	"iter"
	"log/slog"

	"github.com/keyzerra/claude-code-router-go/internal/domain/message"
	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
	"github.com/keyzerra/claude-code-router-go/internal/domain/provider"
	"github.com/keyzerra/claude-code-router-go/internal/domain/routing"
	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// MessageService mengimplementasikan port.MessageService
// (use case HandleMessage dan StreamMessage).
type MessageService struct {
	catalog  *provider.Catalog
	policy   routing.Policy
	router   routing.Router
	llm      port.LLMClient
	sessions port.SessionUsageStore
	tokens   port.TokenCounter
	log      *slog.Logger
}

// Pastikan MessageService memenuhi kontrak port masuk.
var _ port.MessageService = (*MessageService)(nil)

// NewMessageService merangkai use case dengan dependensinya.
func NewMessageService(cfg *port.Config, router routing.Router, llm port.LLMClient,
	sessions port.SessionUsageStore, tokens port.TokenCounter, log *slog.Logger) *MessageService {
	if log == nil {
		log = slog.Default()
	}
	return &MessageService{
		catalog:  cfg.Catalog,
		policy:   cfg.Policy,
		router:   router,
		llm:      llm,
		sessions: sessions,
		tokens:   tokens,
		log:      log,
	}
}

// target adalah hasil persiapan: ke provider dan model mana permintaan dikirim.
type target struct {
	provider provider.Provider
	model    string
	session  model.SessionID
}

// prepare menjalankan langkah yang sama untuk Handle dan Stream:
// hitung token, ambil usage sesi, routing, lalu cari provider.
func (s *MessageService) prepare(req *message.Request) (target, error) {
	if err := req.Validate(); err != nil {
		return target{}, err
	}
	session := req.SessionID()
	subagentModel, _ := req.StripSubagentTag() // tag selalu dihapus
	tokens := s.tokens.Count(req)

	var lastUsage *model.Usage
	if session != "" {
		if u, ok := s.sessions.Get(session); ok {
			lastUsage = &u
		}
	}

	decision := s.router.Route(routing.Input{
		Profile: routing.RequestProfile{
			RequestedModel:   req.Model,
			Tokens:           tokens,
			HasThinking:      req.HasThinking(),
			HasWebSearchTool: req.HasWebSearchTool(),
			SubagentModel:    subagentModel,
		},
		LastUsage: lastUsage,
		Policy:    s.policy,
		Catalog:   s.catalog,
	})

	p, modelName, err := s.catalog.Resolve(decision.Ref)
	if err != nil {
		return target{}, err
	}

	// Domain event RequestRouted, dicatat sebagai log.
	s.log.Info("request routed",
		"requested", req.Model,
		"routed_to", decision.Ref.String(),
		"scenario", string(decision.Scenario),
		"reason", decision.Reason,
		"tokens", int(tokens),
		"session", string(session),
	)
	return target{provider: p, model: modelName, session: session}, nil
}

// Handle memproses permintaan non-streaming.
func (s *MessageService) Handle(ctx context.Context, req *message.Request) (*message.Response, error) {
	t, err := s.prepare(req)
	if err != nil {
		return nil, err
	}
	resp, err := s.llm.Complete(ctx, t.provider, t.model, req)
	if err != nil {
		s.log.Warn("provider call failed", "provider", t.provider.Name, "model", t.model, "error", err)
		return nil, err
	}
	s.recordUsage(t.session, resp.Usage)
	return resp, nil
}

// Stream memproses permintaan streaming.
func (s *MessageService) Stream(ctx context.Context, req *message.Request) iter.Seq2[message.StreamEvent, error] {
	return func(yield func(message.StreamEvent, error) bool) {
		t, err := s.prepare(req)
		if err != nil {
			yield(message.StreamEvent{}, err)
			return
		}
		var usage model.Usage
		for ev, err := range s.llm.Stream(ctx, t.provider, t.model, req) {
			if err != nil {
				s.log.Warn("provider stream failed", "provider", t.provider.Name, "model", t.model, "error", err)
				yield(message.StreamEvent{}, err)
				return
			}
			switch {
			case ev.Type == message.EventMessageStart && ev.Message != nil:
				usage = ev.Message.Usage
			case ev.Type == message.EventMessageDelta && ev.Usage != nil:
				if ev.Usage.InputTokens > 0 {
					usage.InputTokens = ev.Usage.InputTokens
				}
				usage.OutputTokens = ev.Usage.OutputTokens
				s.recordUsage(t.session, usage)
			}
			if !yield(ev, nil) {
				return // client berhenti membaca (misalnya koneksi ditutup)
			}
		}
	}
}

// CountTokens menghitung perkiraan token tanpa memanggil provider.
func (s *MessageService) CountTokens(_ context.Context, req *message.Request) model.TokenCount {
	return s.tokens.Count(req)
}

// recordUsage menyimpan usage sesi (domain event UsageRecorded).
func (s *MessageService) recordUsage(session model.SessionID, u model.Usage) {
	if session == "" {
		return
	}
	s.sessions.Put(session, u)
	s.log.Debug("usage recorded", "session", string(session), "input", u.InputTokens, "output", u.OutputTokens)
}
