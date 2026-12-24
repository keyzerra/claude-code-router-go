package openai

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/keyzerra/claude-code-router-go/internal/domain/message"
)

// collect menjalankan translator atas body SSE dan mengembalikan event-nya
// dalam bentuk ringkas "tipe[index]:isi".
func collect(t *testing.T, body string) ([]message.StreamEvent, []string, error) {
	t.Helper()
	var events []message.StreamEvent
	err := newStreamTranslator("m", func(ev message.StreamEvent, err error) bool {
		events = append(events, ev)
		return true
	}).run(strings.NewReader(body))
	var short []string
	for _, ev := range events {
		s := ev.Type
		if ev.Index != nil {
			s += "[" + string(rune('0'+*ev.Index)) + "]"
		}
		switch {
		case ev.ContentBlock != nil:
			s += ":" + ev.ContentBlock.Type
		case ev.Delta != nil && ev.Delta.Type != "":
			s += ":" + ev.Delta.Text + ev.Delta.PartialJSON + ev.Delta.Thinking
		case ev.Delta != nil && ev.Delta.StopReason != nil:
			s += ":" + *ev.Delta.StopReason
		}
		short = append(short, s)
	}
	return events, short, err
}

func sse(chunks ...string) string {
	var sb strings.Builder
	sb.WriteString(": komentar diabaikan\n\n")
	for _, c := range chunks {
		sb.WriteString("data: " + c + "\n\n")
	}
	sb.WriteString("data: [DONE]\n\n")
	return sb.String()
}

func TestStreamText(t *testing.T) {
	events, got, err := collect(t, sse(
		`{"id":"c1","choices":[{"delta":{"role":"assistant","content":"Ha"}}]}`,
		`{"id":"c1","choices":[{"delta":{"content":"lo"}}]}`,
		`{"id":"c1","choices":[{"delta":{},"finish_reason":"stop"}]}`,
		`{"id":"c1","choices":[],"usage":{"prompt_tokens":5,"completion_tokens":2}}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	want := "message_start content_block_start[0]:text content_block_delta[0]:Ha content_block_delta[0]:lo content_block_stop[0] message_delta:end_turn message_stop"
	if s := strings.Join(got, " "); s != want {
		t.Fatalf("dapat  %s\ningin %s", s, want)
	}
	if u := events[len(events)-2].Usage; u.InputTokens != 5 || u.OutputTokens != 2 {
		t.Fatalf("usage salah: %+v", u)
	}
}

func TestStreamReasoningThenTextThenTools(t *testing.T) {
	_, got, err := collect(t, sse(
		`{"choices":[{"delta":{"reasoning_content":"mikir"}}]}`,
		`{"choices":[{"delta":{"content":"cek"}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"x","arguments":""}}]}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"k\":"}}]}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"1}"}}]}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":1,"id":"b","function":{"name":"y","arguments":"{}"}}]}}]}`,
		`{"choices":[{"delta":{},"finish_reason":"tool_calls"}]}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"message_start",
		"content_block_start[0]:thinking", "content_block_delta[0]:mikir", "content_block_stop[0]",
		"content_block_start[1]:text", "content_block_delta[1]:cek", "content_block_stop[1]",
		"content_block_start[2]:tool_use", `content_block_delta[2]:{"k":`, "content_block_delta[2]:1}", "content_block_stop[2]",
		"content_block_start[3]:tool_use", "content_block_delta[3]:{}", "content_block_stop[3]",
		"message_delta:tool_use", "message_stop",
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("dapat\n%s\ningin\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestStreamEmptyBodyStillCompletes(t *testing.T) {
	_, got, err := collect(t, "data: [DONE]\n\n")
	if err != nil {
		t.Fatal(err)
	}
	if s := strings.Join(got, " "); s != "message_start message_delta:end_turn message_stop" {
		t.Fatalf("dapat %s", s)
	}
}

func TestStreamErrors(t *testing.T) {
	if _, _, err := collect(t, sse(`{"error":{"message":"kuota habis"}}`)); err == nil || !strings.Contains(err.Error(), "kuota habis") {
		t.Fatalf("error dari provider harus diteruskan, dapat %v", err)
	}
	if _, _, err := collect(t, sse(`{bukan json`)); err == nil {
		t.Fatal("chunk rusak harus error")
	}
}

func TestStreamStopsWhenConsumerStops(t *testing.T) {
	n := 0
	err := newStreamTranslator("m", func(message.StreamEvent, error) bool {
		n++
		return false // berhenti setelah event pertama
	}).run(strings.NewReader(sse(`{"choices":[{"delta":{"content":"a"}}]}`, `{"choices":[{"delta":{"content":"b"}}]}`)))
	if err != nil || n != 1 {
		t.Fatalf("harus berhenti setelah 1 event, dapat %d (%v)", n, err)
	}
}

func TestStreamEventsAreValidAnthropicJSON(t *testing.T) {
	events, _, _ := collect(t, sse(`{"choices":[{"delta":{"content":"a"}}]}`))
	start, _ := json.Marshal(events[1])
	if string(start) != `{"type":"content_block_start","index":0,"content_block":{"text":"","type":"text"}}` {
		t.Fatalf("content_block_start salah: %s", start)
	}
}
