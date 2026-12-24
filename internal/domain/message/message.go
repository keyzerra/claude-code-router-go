// Package message memodelkan percakapan dalam format Anthropic Messages.
//
// Format ini adalah "published language" yang dipakai client (Claude Code),
// sehingga dijadikan bahasa domain. Tag JSON sengaja dipertahankan di sini
// (keputusan pragmatis): encoding/json adalah standard library tanpa I/O,
// dan menghindari duplikasi puluhan struct DTO yang isinya identik.
package message

import (
	"encoding/json"

	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
)

// Jenis content block.
const (
	BlockText       = "text"
	BlockImage      = "image"
	BlockToolUse    = "tool_use"
	BlockToolResult = "tool_result"
	BlockThinking   = "thinking"
)

// Request adalah satu permintaan percakapan dari client.
type Request struct {
	Model         string      `json:"model"`
	Messages      []Message   `json:"messages"`
	System        Content     `json:"system,omitempty"`
	MaxTokens     int         `json:"max_tokens,omitempty"`
	Temperature   *float64    `json:"temperature,omitempty"`
	TopP          *float64    `json:"top_p,omitempty"`
	TopK          *int        `json:"top_k,omitempty"`
	StopSequences []string    `json:"stop_sequences,omitempty"`
	Stream        bool        `json:"stream,omitempty"`
	Tools         []Tool      `json:"tools,omitempty"`
	ToolChoice    *ToolChoice `json:"tool_choice,omitempty"`
	Thinking      *Thinking   `json:"thinking,omitempty"`
	Metadata      *Metadata   `json:"metadata,omitempty"`
}

// Message adalah satu giliran percakapan.
type Message struct {
	Role    string  `json:"role"` // "user" atau "assistant"
	Content Content `json:"content"`
}

// Content adalah daftar content block. Saat dibaca dari JSON, teks biasa
// ("halo") otomatis diubah menjadi satu block bertipe text.
type Content []ContentBlock

// UnmarshalJSON menerima string maupun array block.
func (c *Content) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		*c = Content{{Type: BlockText, Text: s}}
		return nil
	}
	var blocks []ContentBlock
	if err := json.Unmarshal(data, &blocks); err != nil {
		return err
	}
	*c = blocks
	return nil
}

// ContentBlock adalah satu potongan isi pesan (teks, gambar, pemanggilan tool, dll.).
type ContentBlock struct {
	Type string `json:"type"`

	// text
	Text string `json:"text,omitempty"`

	// image
	Source *ImageSource `json:"source,omitempty"`

	// tool_use
	ID    string          `json:"id,omitempty"`
	Name  string          `json:"name,omitempty"`
	Input json.RawMessage `json:"input,omitempty"`

	// tool_result
	ToolUseID string  `json:"tool_use_id,omitempty"`
	Content   Content `json:"content,omitempty"`
	IsError   bool    `json:"is_error,omitempty"`

	// thinking
	Thinking  string `json:"thinking,omitempty"`
	Signature string `json:"signature,omitempty"`
}

// MarshalJSON menulis hanya field yang relevan untuk tiap jenis block,
// termasuk field wajib yang kosong (misalnya "text": "" saat stream dimulai).
func (b ContentBlock) MarshalJSON() ([]byte, error) {
	out := map[string]any{"type": b.Type}
	switch b.Type {
	case BlockText:
		out["text"] = b.Text
	case BlockImage:
		out["source"] = b.Source
	case BlockToolUse:
		input := b.Input
		if len(input) == 0 {
			input = json.RawMessage("{}")
		}
		out["id"], out["name"], out["input"] = b.ID, b.Name, input
	case BlockToolResult:
		out["tool_use_id"] = b.ToolUseID
		if b.Content != nil {
			out["content"] = b.Content
		}
		if b.IsError {
			out["is_error"] = true
		}
	case BlockThinking:
		out["thinking"], out["signature"] = b.Thinking, b.Signature
	}
	return json.Marshal(out)
}

// ImageSource adalah sumber gambar: base64 atau URL.
type ImageSource struct {
	Type      string `json:"type"` // "base64" atau "url"
	MediaType string `json:"media_type,omitempty"`
	Data      string `json:"data,omitempty"`
	URL       string `json:"url,omitempty"`
}

// Tool adalah definisi tool yang boleh dipanggil model.
// Tool bawaan server (misalnya web_search) memakai field Type dan tanpa InputSchema.
type Tool struct {
	Type        string          `json:"type,omitempty"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema,omitempty"`
}

// ToolChoice mengatur apakah/tool mana yang harus dipakai model.
type ToolChoice struct {
	Type string `json:"type"` // auto, any, tool, none
	Name string `json:"name,omitempty"`
}

// Thinking mengaktifkan mode penalaran (extended thinking).
type Thinking struct {
	Type         string `json:"type"`
	BudgetTokens int    `json:"budget_tokens,omitempty"`
}

// Metadata berisi informasi tambahan dari client.
type Metadata struct {
	UserID string `json:"user_id,omitempty"`
}

// Response adalah balasan lengkap (non-streaming) dalam format Anthropic.
type Response struct {
	ID           string         `json:"id"`
	Type         string         `json:"type"` // selalu "message"
	Role         string         `json:"role"` // selalu "assistant"
	Model        string         `json:"model"`
	Content      []ContentBlock `json:"content"`
	StopReason   *string        `json:"stop_reason"`
	StopSequence *string        `json:"stop_sequence"`
	Usage        model.Usage    `json:"usage"`
}

// Alasan berhentinya model.
const (
	StopEndTurn   = "end_turn"
	StopMaxTokens = "max_tokens"
	StopToolUse   = "tool_use"
	StopSequence  = "stop_sequence"
)
