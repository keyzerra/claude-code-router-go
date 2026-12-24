package openai

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/keyzerra/claude-code-router-go/internal/domain/message"
)

func decodeReq(t *testing.T, s string) *message.Request {
	t.Helper()
	var r message.Request
	if err := json.Unmarshal([]byte(s), &r); err != nil {
		t.Fatal(err)
	}
	return &r
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestToChatRequestBasic(t *testing.T) {
	temp := 0.5
	r := decodeReq(t, `{"model":"claude-sonnet-4","max_tokens":100,"stop_sequences":["STOP"],
		"system":[{"type":"text","text":"A"},{"type":"text","text":"B"}],
		"messages":[{"role":"user","content":"halo"}]}`)
	r.Temperature = &temp
	got := toChatRequest(r, "deepseek-chat", false)

	want := `{"model":"deepseek-chat","messages":[{"role":"system","content":"A\n\nB"},{"role":"user","content":"halo"}],"max_tokens":100,"temperature":0.5,"stop":["STOP"]}`
	if s := asJSON(t, got); s != want {
		t.Fatalf("dapat  %s\ningin %s", s, want)
	}
}

func TestToChatRequestStreamAddsUsageOption(t *testing.T) {
	got := toChatRequest(decodeReq(t, `{"model":"m","messages":[{"role":"user","content":"x"}]}`), "m", true)
	if !got.Stream || got.StreamOptions == nil || !got.StreamOptions.IncludeUsage {
		t.Fatalf("stream harus meminta usage: %+v", got)
	}
}

func TestToChatRequestToolConversation(t *testing.T) {
	r := decodeReq(t, `{"model":"m",
		"tools":[{"name":"cuaca","description":"cek","input_schema":{"type":"object"}},
		         {"type":"web_search_20250305","name":"web_search"}],
		"tool_choice":{"type":"tool","name":"cuaca"},
		"messages":[
		  {"role":"user","content":"cuaca?"},
		  {"role":"assistant","content":[{"type":"thinking","thinking":"hmm","signature":"s"},
		                                 {"type":"text","text":"cek dulu"},
		                                 {"type":"tool_use","id":"t1","name":"cuaca","input":{"kota":"Bandung"}}]},
		  {"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"Cerah"},
		                            {"type":"text","text":"terima kasih"}]}]}`)
	got := toChatRequest(r, "m", false)

	if len(got.Tools) != 1 || got.Tools[0].Function.Name != "cuaca" {
		t.Fatalf("tool bawaan server harus dibuang, dapat %+v", got.Tools)
	}
	if s := asJSON(t, got.ToolChoice); s != `{"function":{"name":"cuaca"},"type":"function"}` {
		t.Fatalf("tool_choice salah: %s", s)
	}
	msgs := asJSON(t, got.Messages)
	want := `[{"role":"user","content":"cuaca?"},` +
		`{"role":"assistant","content":"cek dulu","tool_calls":[{"id":"t1","type":"function","function":{"name":"cuaca","arguments":"{\"kota\":\"Bandung\"}"}}]},` +
		`{"role":"tool","content":"Cerah","tool_call_id":"t1"},` +
		`{"role":"user","content":"terima kasih"}]`
	if msgs != want {
		t.Fatalf("dapat  %s\ningin %s", msgs, want)
	}
}

func TestToChatRequestImageAndToolError(t *testing.T) {
	r := decodeReq(t, `{"model":"m","messages":[{"role":"user","content":[
		{"type":"tool_result","tool_use_id":"t1","is_error":true,"content":[{"type":"text","text":"gagal"}]},
		{"type":"text","text":"lihat"},
		{"type":"image","source":{"type":"base64","media_type":"image/png","data":"QUJD"}},
		{"type":"image","source":{"type":"url","url":"https://contoh.id/a.png"}}]}]}`)
	msgs := asJSON(t, toChatRequest(r, "m", false).Messages)
	for _, part := range []string{
		`{"role":"tool","content":"Error: gagal","tool_call_id":"t1"}`,
		`{"type":"image_url","image_url":{"url":"data:image/png;base64,QUJD"}}`,
		`{"type":"image_url","image_url":{"url":"https://contoh.id/a.png"}}`,
		`{"type":"text","text":"lihat"}`,
	} {
		if !strings.Contains(msgs, part) {
			t.Errorf("tidak ada %s di\n%s", part, msgs)
		}
	}
}

func TestToolChoiceMapping(t *testing.T) {
	tests := map[string]string{"auto": `"auto"`, "any": `"required"`, "none": `"none"`}
	for in, want := range tests {
		if got := asJSON(t, toolChoice(&message.ToolChoice{Type: in})); got != want {
			t.Errorf("%s: dapat %s, ingin %s", in, got, want)
		}
	}
}

func TestFromChatResponseText(t *testing.T) {
	var resp chatResponse
	_ = json.Unmarshal([]byte(`{"id":"c1","choices":[{"message":{"content":"halo","reasoning_content":"mikir"},"finish_reason":"length"}],
		"usage":{"prompt_tokens":10,"completion_tokens":4}}`), &resp)
	got := asJSON(t, fromChatResponse(resp, "deepseek-reasoner"))
	want := `{"id":"c1","type":"message","role":"assistant","model":"deepseek-reasoner",` +
		`"content":[{"signature":"","thinking":"mikir","type":"thinking"},{"text":"halo","type":"text"}],` +
		`"stop_reason":"max_tokens","stop_sequence":null,"usage":{"input_tokens":10,"output_tokens":4}}`
	if got != want {
		t.Fatalf("dapat  %s\ningin %s", got, want)
	}
}

func TestFromChatResponseToolCalls(t *testing.T) {
	var resp chatResponse
	_ = json.Unmarshal([]byte(`{"choices":[{"message":{"content":null,"tool_calls":[
		{"id":"call_1","type":"function","function":{"name":"cuaca","arguments":"{\"kota\":\"Bandung\"}"}},
		{"id":"call_2","type":"function","function":{"name":"rusak","arguments":"bukan json"}},
		{"type":"function","function":{"name":"kosong","arguments":""}}]},"finish_reason":"stop"}]}`), &resp)
	out := fromChatResponse(resp, "m")

	if *out.StopReason != message.StopToolUse {
		t.Fatalf("ada tool call -> stop_reason harus tool_use, dapat %s", *out.StopReason)
	}
	if len(out.Content) != 3 || !strings.HasPrefix(out.ID, "msg_") {
		t.Fatalf("hasil salah: %+v", out)
	}
	if string(out.Content[0].Input) != `{"kota":"Bandung"}` {
		t.Errorf("argumen valid harus dipakai apa adanya: %s", out.Content[0].Input)
	}
	if string(out.Content[1].Input) != `{"raw_arguments":"bukan json"}` {
		t.Errorf("argumen rusak harus dibungkus: %s", out.Content[1].Input)
	}
	if string(out.Content[2].Input) != `{}` || !strings.HasPrefix(out.Content[2].ID, "toolu_") {
		t.Errorf("argumen kosong / id kosong salah: %+v", out.Content[2])
	}
}

func TestStopReasonMapping(t *testing.T) {
	tests := map[string]string{"stop": "end_turn", "length": "max_tokens", "tool_calls": "tool_use", "": "end_turn", "content_filter": "end_turn"}
	for in, want := range tests {
		if got := stopReason(in); got != want {
			t.Errorf("%q: dapat %s, ingin %s", in, got, want)
		}
	}
}
