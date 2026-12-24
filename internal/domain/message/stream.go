package message

import (
	"encoding/json"

	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
)

// Jenis event streaming (Server-Sent Events) dalam format Anthropic.
const (
	EventMessageStart      = "message_start"
	EventContentBlockStart = "content_block_start"
	EventContentBlockDelta = "content_block_delta"
	EventContentBlockStop  = "content_block_stop"
	EventMessageDelta      = "message_delta"
	EventMessageStop       = "message_stop"
	EventPing              = "ping"
	EventError             = "error"
)

// Jenis delta di dalam content_block_delta.
const (
	DeltaText      = "text_delta"
	DeltaInputJSON = "input_json_delta"
	DeltaThinking  = "thinking_delta"
	DeltaSignature = "signature_delta"
)

// StreamEvent adalah satu event dari balasan bertahap.
type StreamEvent struct {
	Type         string        `json:"type"`
	Message      *Response     `json:"message,omitempty"`
	Index        *int          `json:"index,omitempty"`
	ContentBlock *ContentBlock `json:"content_block,omitempty"`
	Delta        *Delta        `json:"delta,omitempty"`
	Usage        *model.Usage  `json:"usage,omitempty"`
	Error        *ErrorBody    `json:"error,omitempty"`
}

// Delta adalah potongan perubahan. Untuk content_block_delta, Type terisi;
// untuk message_delta, yang terisi adalah StopReason/StopSequence.
type Delta struct {
	Type         string
	Text         string
	PartialJSON  string
	Thinking     string
	Signature    string
	StopReason   *string
	StopSequence *string
}

// MarshalJSON menulis field sesuai jenis delta.
func (d Delta) MarshalJSON() ([]byte, error) {
	switch d.Type {
	case DeltaText:
		return json.Marshal(map[string]any{"type": d.Type, "text": d.Text})
	case DeltaInputJSON:
		return json.Marshal(map[string]any{"type": d.Type, "partial_json": d.PartialJSON})
	case DeltaThinking:
		return json.Marshal(map[string]any{"type": d.Type, "thinking": d.Thinking})
	case DeltaSignature:
		return json.Marshal(map[string]any{"type": d.Type, "signature": d.Signature})
	default: // delta milik message_delta
		return json.Marshal(map[string]any{"stop_reason": d.StopReason, "stop_sequence": d.StopSequence})
	}
}

// ErrorBody adalah isi event error.
type ErrorBody struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// IntPtr membantu mengisi field Index.
func IntPtr(i int) *int { return &i }

// StringPtr membantu mengisi field bertipe *string.
func StringPtr(s string) *string { return &s }
