package application

import (
	"context"
	"errors"
	"io"
	"iter"
	"log/slog"
	"testing"

	"github.com/keyzerra/claude-code-router-go/internal/domain/message"
	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
	"github.com/keyzerra/claude-code-router-go/internal/domain/provider"
	"github.com/keyzerra/claude-code-router-go/internal/domain/routing"
	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// ---- fake port: menggantikan adapter sungguhan, tanpa jaringan ----

type fakeLLM struct {
	gotProvider string
	gotModel    string
	gotReq      *message.Request
	resp        *message.Response
	events      []message.StreamEvent
	err         error
}

func (f *fakeLLM) Complete(_ context.Context, p provider.Provider, m string, req *message.Request) (*message.Response, error) {
	f.gotProvider, f.gotModel, f.gotReq = p.Name, m, req
	return f.resp, f.err
}

func (f *fakeLLM) Stream(_ context.Context, p provider.Provider, m string, req *message.Request) iter.Seq2[message.StreamEvent, error] {
	f.gotProvider, f.gotModel, f.gotReq = p.Name, m, req
	return func(yield func(message.StreamEvent, error) bool) {
		for _, ev := range f.events {
			if !yield(ev, nil) {
				return
			}
		}
		if f.err != nil {
			yield(message.StreamEvent{}, f.err)
		}
	}
}

type fakeStore struct {
	data map[model.SessionID]model.Usage
}

func (s *fakeStore) Get(id model.SessionID) (model.Usage, bool) { u, ok := s.data[id]; return u, ok }
func (s *fakeStore) Put(id model.SessionID, u model.Usage)      { s.data[id] = u }

type fixedCounter model.TokenCount

func (c fixedCounter) Count(*message.Request) model.TokenCount { return model.TokenCount(c) }

// ---- helper ----

func newService(t *testing.T, llm port.LLMClient, store port.SessionUsageStore, tokens port.TokenCounter) *MessageService {
	t.Helper()
	p, err := provider.NewProvider("mock", "http://127.0.0.1:9999", "k", []string{"pintar", "cepat", "panjang"}, "")
	if err != nil {
		t.Fatal(err)
	}
	cat, _ := provider.NewCatalog(p)
	pol, err := routing.NewPolicy(map[model.Scenario]model.ModelRef{
		model.ScenarioDefault:     {Provider: "mock", Model: "pintar"},
		model.ScenarioBackground:  {Provider: "mock", Model: "cepat"},
		model.ScenarioLongContext: {Provider: "mock", Model: "panjang"},
	}, 1000, cat)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &port.Config{Catalog: cat, Policy: pol}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewMessageService(cfg, routing.DefaultRouter(), llm, store, tokens, quiet)
}

func request(modelName string) *message.Request {
	return &message.Request{
		Model:    modelName,
		Messages: []message.Message{{Role: "user", Content: message.Content{{Type: message.BlockText, Text: "halo"}}}},
		Metadata: &message.Metadata{UserID: "user_x__session_s1"},
	}
}

// ---- test ----

func TestHandleRoutesAndRecordsUsage(t *testing.T) {
	llm := &fakeLLM{resp: &message.Response{Usage: model.Usage{InputTokens: 11, OutputTokens: 3}}}
	store := &fakeStore{data: map[model.SessionID]model.Usage{}}
	svc := newService(t, llm, store, fixedCounter(5))

	if _, err := svc.Handle(context.Background(), request("claude-haiku-4-5")); err != nil {
		t.Fatal(err)
	}
	if llm.gotProvider != "mock" || llm.gotModel != "cepat" {
		t.Fatalf("haiku harus ke mock/cepat, dapat %s/%s", llm.gotProvider, llm.gotModel)
	}
	if got := store.data["s1"]; got.InputTokens != 11 || got.OutputTokens != 3 {
		t.Fatalf("usage sesi tidak tersimpan: %+v", got)
	}
}

func TestHandleUsesSessionUsageForLongContext(t *testing.T) {
	llm := &fakeLLM{resp: &message.Response{}}
	store := &fakeStore{data: map[model.SessionID]model.Usage{"s1": {InputTokens: 5000}}}
	svc := newService(t, llm, store, fixedCounter(25_000))

	if _, err := svc.Handle(context.Background(), request("claude-sonnet-4")); err != nil {
		t.Fatal(err)
	}
	if llm.gotModel != "panjang" {
		t.Fatalf("harus ke model longContext, dapat %s", llm.gotModel)
	}
}

func TestHandleStripsSubagentTagBeforeCallingProvider(t *testing.T) {
	llm := &fakeLLM{resp: &message.Response{}}
	svc := newService(t, llm, &fakeStore{data: map[model.SessionID]model.Usage{}}, fixedCounter(1))
	req := request("claude-sonnet-4")
	req.System = message.Content{{Type: message.BlockText, Text: "<CCR-SUBAGENT-MODEL>mock,cepat</CCR-SUBAGENT-MODEL>Tugas."}}

	if _, err := svc.Handle(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if llm.gotModel != "cepat" {
		t.Fatalf("subagent harus ke cepat, dapat %s", llm.gotModel)
	}
	if got := llm.gotReq.System[0].Text; got != "Tugas." {
		t.Fatalf("tag masih terkirim ke provider: %q", got)
	}
}

func TestHandleValidationAndProviderErrors(t *testing.T) {
	llm := &fakeLLM{}
	svc := newService(t, llm, &fakeStore{data: map[model.SessionID]model.Usage{}}, fixedCounter(1))

	if _, err := svc.Handle(context.Background(), &message.Request{Model: "m"}); !errors.Is(err, message.ErrNoMessages) {
		t.Fatalf("ingin ErrNoMessages, dapat %v", err)
	}
	if llm.gotReq != nil {
		t.Fatal("provider tidak boleh dipanggil untuk permintaan tidak valid")
	}

	llm.err = &port.ProviderError{Provider: "mock", Status: 500}
	_, err := svc.Handle(context.Background(), request("claude-sonnet-4"))
	var perr *port.ProviderError
	if !errors.As(err, &perr) || perr.Status != 500 {
		t.Fatalf("error provider harus diteruskan, dapat %v", err)
	}
}

func TestStreamForwardsEventsAndRecordsUsage(t *testing.T) {
	events := []message.StreamEvent{
		{Type: message.EventMessageStart, Message: &message.Response{Usage: model.Usage{InputTokens: 0}}},
		{Type: message.EventContentBlockDelta, Index: message.IntPtr(0), Delta: &message.Delta{Type: message.DeltaText, Text: "hai"}},
		{Type: message.EventMessageDelta, Usage: &model.Usage{InputTokens: 42, OutputTokens: 9}},
		{Type: message.EventMessageStop},
	}
	llm := &fakeLLM{events: events}
	store := &fakeStore{data: map[model.SessionID]model.Usage{}}
	svc := newService(t, llm, store, fixedCounter(1))

	var got []string
	for ev, err := range svc.Stream(context.Background(), request("claude-sonnet-4")) {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, ev.Type)
	}
	if len(got) != len(events) {
		t.Fatalf("jumlah event salah: %v", got)
	}
	if u := store.data["s1"]; u.InputTokens != 42 || u.OutputTokens != 9 {
		t.Fatalf("usage dari message_delta tidak tersimpan: %+v", u)
	}
}

func TestStreamReportsErrors(t *testing.T) {
	svc := newService(t, &fakeLLM{}, &fakeStore{data: map[model.SessionID]model.Usage{}}, fixedCounter(1))
	for _, err := range svc.Stream(context.Background(), &message.Request{}) {
		if !errors.Is(err, message.ErrMissingModel) {
			t.Fatalf("ingin ErrMissingModel, dapat %v", err)
		}
		return
	}
	t.Fatal("stream harus mengirim error")
}

func TestStreamStopsWhenConsumerStops(t *testing.T) {
	events := []message.StreamEvent{{Type: "a"}, {Type: "b"}, {Type: "c"}}
	svc := newService(t, &fakeLLM{events: events}, &fakeStore{data: map[model.SessionID]model.Usage{}}, fixedCounter(1))
	n := 0
	for range svc.Stream(context.Background(), request("claude-sonnet-4")) {
		n++
		break // client menutup koneksi setelah event pertama
	}
	if n != 1 {
		t.Fatalf("harus berhenti setelah 1 event, dapat %d", n)
	}
}

func TestCountTokens(t *testing.T) {
	svc := newService(t, &fakeLLM{}, &fakeStore{data: map[model.SessionID]model.Usage{}}, fixedCounter(77))
	if got := svc.CountTokens(context.Background(), request("m")); got != 77 {
		t.Fatalf("dapat %d", got)
	}
}
