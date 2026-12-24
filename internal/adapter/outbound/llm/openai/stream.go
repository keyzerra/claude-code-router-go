package openai

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/keyzerra/claude-code-router-go/internal/domain/message"
	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
)

// blockKind adalah jenis content block yang sedang terbuka di stream.
type blockKind int

const (
	blockNone blockKind = iota
	blockText
	blockThinking
	blockTool
)

// streamTranslator mengubah chunk SSE OpenAI menjadi event SSE Anthropic.
//
// OpenAI mengirim potongan teks/tool call tanpa konsep "block"; Anthropic
// mengharuskan setiap potongan berada di dalam block yang dibuka
// (content_block_start) dan ditutup (content_block_stop). Struct ini
// menyimpan state yang dibutuhkan untuk itu.
type streamTranslator struct {
	model string
	yield func(message.StreamEvent, error) bool

	started    bool
	stopped    bool        // consumer berhenti membaca
	nextIndex  int         // index block Anthropic berikutnya
	open       blockKind   // block yang sedang terbuka
	openIndex  int         // index block yang sedang terbuka
	toolBlocks map[int]int // index tool OpenAI -> index block Anthropic
	stopReason string
	usage      model.Usage
}

func newStreamTranslator(modelName string, yield func(message.StreamEvent, error) bool) *streamTranslator {
	return &streamTranslator{model: modelName, yield: yield, toolBlocks: map[int]int{}}
}

func (t *streamTranslator) emit(ev message.StreamEvent) {
	if t.stopped {
		return
	}
	if !t.yield(ev, nil) {
		t.stopped = true
	}
}

// run membaca seluruh body SSE dari provider.
func (t *streamTranslator) run(body io.Reader) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for scanner.Scan() && !t.stopped {
		line := strings.TrimSpace(scanner.Text())
		data, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue // baris kosong, komentar ":", atau "event:"
		}
		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			break
		}
		var chunk chatChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return fmt.Errorf("chunk stream tidak valid: %w", err)
		}
		if chunk.Error != nil {
			return errors.New("provider mengirim error di tengah stream: " + chunk.Error.Message)
		}
		t.handleChunk(chunk)
	}
	if err := scanner.Err(); err != nil && !t.stopped {
		return fmt.Errorf("membaca stream provider: %w", err)
	}
	t.finish()
	return nil
}

func (t *streamTranslator) start(id string) {
	if t.started {
		return
	}
	t.started = true
	t.emit(message.StreamEvent{
		Type: message.EventMessageStart,
		Message: &message.Response{
			ID: messageID(id), Type: "message", Role: "assistant", Model: t.model,
			Content: []message.ContentBlock{},
		},
	})
}

func (t *streamTranslator) handleChunk(c chatChunk) {
	t.start(c.ID)
	if c.Usage != nil {
		t.usage = model.Usage{InputTokens: c.Usage.PromptTokens, OutputTokens: c.Usage.CompletionTokens}
	}
	if len(c.Choices) == 0 {
		return
	}
	choice := c.Choices[0]
	d := choice.Delta

	if reasoning := firstNonEmpty(d.ReasoningContent, d.Reasoning); reasoning != "" {
		t.ensureOpen(blockThinking, message.ContentBlock{Type: message.BlockThinking})
		t.delta(t.openIndex, message.Delta{Type: message.DeltaThinking, Thinking: reasoning})
	}
	if d.Content != "" {
		t.ensureOpen(blockText, message.ContentBlock{Type: message.BlockText})
		t.delta(t.openIndex, message.Delta{Type: message.DeltaText, Text: d.Content})
	}
	for pos, tc := range d.ToolCalls {
		oaIndex := pos
		if tc.Index != nil {
			oaIndex = *tc.Index
		}
		blockIndex, seen := t.toolBlocks[oaIndex]
		if !seen {
			t.closeOpen()
			blockIndex = t.openBlock(blockTool, message.ContentBlock{
				Type: message.BlockToolUse,
				ID:   firstNonEmpty(tc.ID, newID("toolu_")),
				Name: tc.Function.Name,
			})
			t.toolBlocks[oaIndex] = blockIndex
		}
		if tc.Function.Arguments != "" {
			t.delta(blockIndex, message.Delta{Type: message.DeltaInputJSON, PartialJSON: tc.Function.Arguments})
		}
	}
	if choice.FinishReason != nil && *choice.FinishReason != "" {
		t.stopReason = stopReason(*choice.FinishReason)
	}
}

// ensureOpen membuka block jenis tertentu bila yang terbuka berbeda.
func (t *streamTranslator) ensureOpen(kind blockKind, block message.ContentBlock) {
	if t.open == kind {
		return
	}
	t.closeOpen()
	t.openBlock(kind, block)
}

func (t *streamTranslator) openBlock(kind blockKind, block message.ContentBlock) int {
	idx := t.nextIndex
	t.nextIndex++
	t.open, t.openIndex = kind, idx
	t.emit(message.StreamEvent{Type: message.EventContentBlockStart, Index: message.IntPtr(idx), ContentBlock: &block})
	return idx
}

func (t *streamTranslator) closeOpen() {
	if t.open == blockNone {
		return
	}
	t.emit(message.StreamEvent{Type: message.EventContentBlockStop, Index: message.IntPtr(t.openIndex)})
	t.open = blockNone
}

func (t *streamTranslator) delta(idx int, d message.Delta) {
	t.emit(message.StreamEvent{Type: message.EventContentBlockDelta, Index: message.IntPtr(idx), Delta: &d})
}

// finish menutup block terakhir lalu mengirim message_delta dan message_stop.
func (t *streamTranslator) finish() {
	t.start("")
	t.closeOpen()
	reason := t.stopReason
	if reason == "" {
		reason = message.StopEndTurn
	}
	if len(t.toolBlocks) > 0 {
		reason = message.StopToolUse
	}
	usage := t.usage
	t.emit(message.StreamEvent{
		Type:  message.EventMessageDelta,
		Delta: &message.Delta{StopReason: message.StringPtr(reason)},
		Usage: &usage,
	})
	t.emit(message.StreamEvent{Type: message.EventMessageStop})
}
