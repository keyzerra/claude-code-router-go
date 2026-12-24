package message

import (
	"encoding/json"
	"strings"
	"testing"
)

func decode(t *testing.T, s string) *Request {
	t.Helper()
	var r Request
	if err := json.Unmarshal([]byte(s), &r); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return &r
}

func TestContentAcceptsStringAndBlocks(t *testing.T) {
	r := decode(t, `{"model":"m","system":"kamu asisten","messages":[
		{"role":"user","content":"halo"},
		{"role":"user","content":[{"type":"text","text":"a"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"AAA"}}]}]}`)
	if len(r.System) != 1 || r.System[0].Type != BlockText || r.System[0].Text != "kamu asisten" {
		t.Fatalf("system string tidak diubah jadi block: %+v", r.System)
	}
	if got := r.Messages[0].Content; len(got) != 1 || got[0].Text != "halo" {
		t.Fatalf("content string tidak diubah jadi block: %+v", got)
	}
	if got := r.Messages[1].Content; len(got) != 2 || got[1].Source.MediaType != "image/png" {
		t.Fatalf("content array salah: %+v", got)
	}
}

func TestToolResultContentString(t *testing.T) {
	r := decode(t, `{"model":"m","messages":[{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"Cerah"}]}]}`)
	b := r.Messages[0].Content[0]
	if b.ToolUseID != "t1" || len(b.Content) != 1 || b.Content[0].Text != "Cerah" {
		t.Fatalf("tool_result salah: %+v", b)
	}
}

func TestSessionID(t *testing.T) {
	tests := map[string]string{
		// format lama
		"user_abc_account__session_1234-5678": "1234-5678",
		"user_tanpa_sesi":                     "",
		"":                                    "",
		// format baru Claude Code 2.x: teks JSON
		`{"device_id":"27837354","account_uuid":"","session_id":"17381ea3-210f","cc_entrypoint":"sdk-cli"}`: "17381ea3-210f",
		`{"device_id":"tanpa-sesi"}`: "",
		`{rusak`:                     "",
	}
	for userID, want := range tests {
		r := &Request{Metadata: &Metadata{UserID: userID}}
		if got := string(r.SessionID()); got != want {
			t.Errorf("user_id %q: dapat %q, ingin %q", userID, got, want)
		}
	}
	if (&Request{}).SessionID() != "" {
		t.Error("tanpa metadata harus kosong")
	}
}

func TestHasThinkingAndWebSearch(t *testing.T) {
	r := &Request{}
	if r.HasThinking() || r.HasWebSearchTool() {
		t.Fatal("request kosong tidak boleh terdeteksi")
	}
	r.Thinking = &Thinking{Type: "enabled", BudgetTokens: 1024}
	if !r.HasThinking() {
		t.Fatal("thinking enabled harus terdeteksi")
	}
	r.Thinking.Type = "disabled"
	if r.HasThinking() {
		t.Fatal("thinking disabled tidak boleh terdeteksi")
	}
	// Claude Code 2.x mengirim "adaptive" di setiap permintaan: bukan permintaan khusus thinking.
	r.Thinking.Type = ThinkingAdaptive
	if r.HasThinking() {
		t.Fatal("thinking adaptive tidak boleh dianggap permintaan thinking")
	}
	r.Tools = []Tool{{Name: "cuaca"}, {Type: "web_search_20250305", Name: "web_search"}}
	if !r.HasWebSearchTool() {
		t.Fatal("tool web_search harus terdeteksi")
	}
}

func TestStripSubagentTag(t *testing.T) {
	r := &Request{System: Content{
		{Type: BlockText, Text: "Kamu asisten."},
		{Type: BlockText, Text: "<CCR-SUBAGENT-MODEL>mock,model-x</CCR-SUBAGENT-MODEL>Kerjakan."},
	}}
	got, ok := r.StripSubagentTag()
	if !ok || got != "mock,model-x" {
		t.Fatalf("dapat %q %v", got, ok)
	}
	if r.System[1].Text != "Kerjakan." {
		t.Fatalf("tag tidak terhapus: %q", r.System[1].Text)
	}
	if _, ok := r.StripSubagentTag(); ok {
		t.Fatal("pemanggilan kedua tidak boleh menemukan tag lagi")
	}
}

func TestTokenTexts(t *testing.T) {
	r := decode(t, `{"model":"m","system":"SYS","messages":[
		{"role":"user","content":"halo"},
		{"role":"assistant","content":[{"type":"tool_use","id":"t","name":"x","input":{"a":1}}]},
		{"role":"user","content":[{"type":"tool_result","tool_use_id":"t","content":"hasil"}]}],
		"tools":[{"name":"cuaca","description":"cek","input_schema":{"type":"object"}}]}`)
	got := strings.Join(r.TokenTexts(), "|")
	want := `halo|{"a":1}|hasil|SYS|cuacacek|{"type":"object"}`
	if got != want {
		t.Fatalf("dapat  %s\ningin %s", got, want)
	}
}

func TestValidate(t *testing.T) {
	if err := (&Request{Messages: []Message{{}}}).Validate(); err != ErrMissingModel {
		t.Fatalf("ingin ErrMissingModel, dapat %v", err)
	}
	if err := (&Request{Model: "m"}).Validate(); err != ErrNoMessages {
		t.Fatalf("ingin ErrNoMessages, dapat %v", err)
	}
	if err := (&Request{Model: "m", Messages: []Message{{}}}).Validate(); err != nil {
		t.Fatalf("error tak terduga: %v", err)
	}
}

func TestContentBlockMarshalKeepsRequiredFields(t *testing.T) {
	tests := []struct {
		block ContentBlock
		want  string
	}{
		{ContentBlock{Type: BlockText}, `{"text":"","type":"text"}`},
		{ContentBlock{Type: BlockToolUse, ID: "t1", Name: "x"}, `{"id":"t1","input":{},"name":"x","type":"tool_use"}`},
		{ContentBlock{Type: BlockThinking, Thinking: "hmm"}, `{"signature":"","thinking":"hmm","type":"thinking"}`},
	}
	for _, tt := range tests {
		got, err := json.Marshal(tt.block)
		if err != nil || string(got) != tt.want {
			t.Errorf("dapat %s (%v), ingin %s", got, err, tt.want)
		}
	}
}

func TestDeltaMarshal(t *testing.T) {
	tests := []struct {
		delta Delta
		want  string
	}{
		{Delta{Type: DeltaText, Text: "hai"}, `{"text":"hai","type":"text_delta"}`},
		{Delta{Type: DeltaInputJSON, PartialJSON: `{"a"`}, `{"partial_json":"{\"a\"","type":"input_json_delta"}`},
		{Delta{StopReason: StringPtr(StopEndTurn)}, `{"stop_reason":"end_turn","stop_sequence":null}`},
	}
	for _, tt := range tests {
		got, err := json.Marshal(tt.delta)
		if err != nil || string(got) != tt.want {
			t.Errorf("dapat %s (%v), ingin %s", got, err, tt.want)
		}
	}
}
