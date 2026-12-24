package message

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
)

// sessionMarker memisahkan bagian sesi di metadata.user_id
// (contoh: "user_abc_account__session_1234").
const sessionMarker = "_session_"

// subagentTag menangkap tag <CCR-SUBAGENT-MODEL>provider,model</CCR-SUBAGENT-MODEL>.
var subagentTag = regexp.MustCompile(`(?s)<CCR-SUBAGENT-MODEL>(.*?)</CCR-SUBAGENT-MODEL>`)

// SessionID mengambil identitas sesi dari metadata.user_id. Dua format didukung:
//   - format baru (Claude Code 2.x): teks JSON, misalnya
//     {"device_id":"...","session_id":"1738..."}
//   - format lama: "user_abc_account__session_1234"
func (r *Request) SessionID() model.SessionID {
	if r.Metadata == nil {
		return ""
	}
	userID := strings.TrimSpace(r.Metadata.UserID)
	if strings.HasPrefix(userID, "{") {
		var v struct {
			SessionID string `json:"session_id"`
		}
		if err := json.Unmarshal([]byte(userID), &v); err == nil {
			return model.SessionID(v.SessionID)
		}
	}
	_, after, found := strings.Cut(userID, sessionMarker)
	if !found {
		return ""
	}
	return model.SessionID(after)
}

// Jenis thinking.
const (
	ThinkingEnabled  = "enabled"  // client meminta thinking dengan budget token
	ThinkingAdaptive = "adaptive" // model boleh berpikir bila perlu (bawaan Claude Code 2.x)
	ThinkingDisabled = "disabled"
)

// HasThinking bernilai true bila client SECARA KHUSUS meminta mode penalaran
// (thinking.type = "enabled"). Nilai "adaptive" tidak dihitung, karena
// Claude Code 2.x mengirimnya di SETIAP permintaan; bila dihitung, semua
// permintaan akan masuk route think dan route default tidak pernah terpakai.
func (r *Request) HasThinking() bool {
	return r.Thinking != nil && r.Thinking.Type == ThinkingEnabled
}

// HasWebSearchTool bernilai true bila ada tool pencarian web bawaan server.
func (r *Request) HasWebSearchTool() bool {
	for _, t := range r.Tools {
		if strings.HasPrefix(t.Type, "web_search") {
			return true
		}
	}
	return false
}

// StripSubagentTag mencari tag <CCR-SUBAGENT-MODEL> di system prompt,
// MENGHAPUSNYA, lalu mengembalikan isinya.
func (r *Request) StripSubagentTag() (string, bool) {
	for i, block := range r.System {
		if block.Type != BlockText {
			continue
		}
		m := subagentTag.FindStringSubmatchIndex(block.Text)
		if m == nil {
			continue
		}
		value := strings.TrimSpace(block.Text[m[2]:m[3]])
		r.System[i].Text = block.Text[:m[0]] + block.Text[m[1]:]
		return value, true
	}
	return "", false
}

// TokenTexts mengumpulkan semua teks yang dihitung sebagai token:
// isi pesan (text, input tool_use, isi tool_result), system prompt,
// dan definisi tool (nama + deskripsi, serta schema).
func (r *Request) TokenTexts() []string {
	var texts []string
	for _, m := range r.Messages {
		for _, b := range m.Content {
			switch b.Type {
			case BlockText:
				texts = append(texts, b.Text)
			case BlockToolUse:
				texts = append(texts, string(b.Input))
			case BlockToolResult:
				texts = append(texts, toolResultText(b.Content))
			}
		}
	}
	for _, b := range r.System {
		if b.Type == BlockText {
			texts = append(texts, b.Text)
		}
	}
	for _, t := range r.Tools {
		if t.Description != "" {
			texts = append(texts, t.Name+t.Description)
		}
		if len(t.InputSchema) > 0 {
			texts = append(texts, string(t.InputSchema))
		}
	}
	return texts
}

// toolResultText: bila isinya teks saja, teks digabung; selain itu dipakai bentuk JSON-nya.
func toolResultText(c Content) string {
	var sb strings.Builder
	for _, b := range c {
		if b.Type != BlockText {
			raw, _ := json.Marshal(c)
			return string(raw)
		}
		sb.WriteString(b.Text)
	}
	return sb.String()
}

// Validate memeriksa field wajib sebuah permintaan.
func (r *Request) Validate() error {
	if strings.TrimSpace(r.Model) == "" {
		return ErrMissingModel
	}
	if len(r.Messages) == 0 {
		return ErrNoMessages
	}
	return nil
}
