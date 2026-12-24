package tokenizer

import (
	"testing"

	"github.com/keyzerra/claude-code-router-go/internal/domain/message"
)

func req(texts ...string) *message.Request {
	r := &message.Request{Model: "m"}
	for _, t := range texts {
		r.Messages = append(r.Messages, message.Message{Role: "user", Content: message.Content{{Type: message.BlockText, Text: t}}})
	}
	return r
}

func TestTiktokenCounter(t *testing.T) {
	c, err := NewTiktokenCounter()
	if err != nil {
		t.Fatalf("encoder offline harus bisa dimuat tanpa internet: %v", err)
	}
	// "hello world" = 2 token di cl100k_base.
	if got := c.Count(req("hello world")); got != 2 {
		t.Fatalf("ingin 2 token, dapat %d", got)
	}
	if got := c.Count(req("hello world", "hello world")); got != 4 {
		t.Fatalf("ingin 4 token, dapat %d", got)
	}
	if got := c.Count(req()); got != 0 {
		t.Fatalf("permintaan kosong harus 0, dapat %d", got)
	}
}

func TestEstimateCounter(t *testing.T) {
	tests := map[string]int{"": 0, "abcd": 1, "abcde": 2, "halo dunia!!": 3}
	for text, want := range tests {
		if got := int(EstimateCounter{}.Count(req(text))); got != want {
			t.Errorf("%q: ingin %d, dapat %d", text, want, got)
		}
	}
}
