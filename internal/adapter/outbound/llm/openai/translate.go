package openai

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strings"

	"github.com/keyzerra/claude-code-router-go/internal/domain/message"
	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
)

// toChatRequest menerjemahkan permintaan Anthropic ke OpenAI Chat Completions.
func toChatRequest(req *message.Request, modelName string, stream bool) chatRequest {
	out := chatRequest{
		Model:       modelName,
		MaxTokens:   req.MaxTokens,
		Temperature: req.Temperature,
		TopP:        req.TopP,
		Stop:        req.StopSequences,
		Stream:      stream,
	}
	if stream {
		out.StreamOptions = &streamOptions{IncludeUsage: true}
	}

	if system := joinText(req.System, "\n\n"); system != "" {
		out.Messages = append(out.Messages, chatMessage{Role: "system", Content: system})
	}
	for _, m := range req.Messages {
		if m.Role == "assistant" {
			out.Messages = append(out.Messages, assistantMessage(m.Content))
		} else {
			out.Messages = append(out.Messages, userMessages(m.Content)...)
		}
	}

	for _, t := range req.Tools {
		if len(t.InputSchema) == 0 {
			continue // tool bawaan server (mis. web_search) tidak punya padanan di OpenAI
		}
		out.Tools = append(out.Tools, chatTool{
			Type:     "function",
			Function: toolFunction{Name: t.Name, Description: t.Description, Parameters: t.InputSchema},
		})
	}
	if len(out.Tools) > 0 && req.ToolChoice != nil {
		out.ToolChoice = toolChoice(req.ToolChoice)
	}
	return out
}

// userMessages: tool_result menjadi pesan role "tool" (harus tepat setelah
// pesan assistant yang memanggilnya); sisanya menjadi satu pesan user.
func userMessages(content message.Content) []chatMessage {
	var out []chatMessage
	var parts []contentPart
	hasImage := false
	for _, b := range content {
		switch b.Type {
		case message.BlockToolResult:
			text := joinText(b.Content, "\n")
			if b.IsError && text != "" {
				text = "Error: " + text
			}
			out = append(out, chatMessage{Role: "tool", ToolCallID: b.ToolUseID, Content: text})
		case message.BlockText:
			parts = append(parts, contentPart{Type: "text", Text: b.Text})
		case message.BlockImage:
			if url := imageToURL(b.Source); url != "" {
				parts = append(parts, contentPart{Type: "image_url", ImageURL: &imageURL{URL: url}})
				hasImage = true
			}
		}
	}
	if len(parts) == 0 {
		return out
	}
	if hasImage {
		return append(out, chatMessage{Role: "user", Content: parts})
	}
	texts := make([]string, len(parts))
	for i, p := range parts {
		texts[i] = p.Text
	}
	return append(out, chatMessage{Role: "user", Content: strings.Join(texts, "\n")})
}

// assistantMessage: teks digabung, tool_use menjadi tool_calls, thinking dibuang.
func assistantMessage(content message.Content) chatMessage {
	msg := chatMessage{Role: "assistant"}
	var texts []string
	for _, b := range content {
		switch b.Type {
		case message.BlockText:
			texts = append(texts, b.Text)
		case message.BlockToolUse:
			args := string(b.Input)
			if args == "" {
				args = "{}"
			}
			msg.ToolCalls = append(msg.ToolCalls, toolCall{
				ID: b.ID, Type: "function", Function: functionCall{Name: b.Name, Arguments: args},
			})
		}
	}
	if len(texts) > 0 {
		msg.Content = strings.Join(texts, "\n")
	}
	return msg
}

func toolChoice(tc *message.ToolChoice) any {
	switch tc.Type {
	case "any":
		return "required"
	case "none":
		return "none"
	case "tool":
		return map[string]any{"type": "function", "function": map[string]string{"name": tc.Name}}
	default:
		return "auto"
	}
}

func imageToURL(src *message.ImageSource) string {
	if src == nil {
		return ""
	}
	if src.Type == "url" {
		return src.URL
	}
	if src.Data != "" {
		return "data:" + src.MediaType + ";base64," + src.Data
	}
	return ""
}

func joinText(c message.Content, sep string) string {
	var texts []string
	for _, b := range c {
		if b.Type == message.BlockText && b.Text != "" {
			texts = append(texts, b.Text)
		}
	}
	return strings.Join(texts, sep)
}

// fromChatResponse menerjemahkan balasan OpenAI ke format Anthropic.
func fromChatResponse(resp chatResponse, modelName string) *message.Response {
	out := &message.Response{
		ID:      messageID(resp.ID),
		Type:    "message",
		Role:    "assistant",
		Model:   modelName,
		Content: []message.ContentBlock{},
	}
	finish := ""
	if len(resp.Choices) > 0 {
		choice := resp.Choices[0]
		finish = choice.FinishReason
		m := choice.Message
		if reasoning := firstNonEmpty(m.ReasoningContent, m.Reasoning); reasoning != "" {
			out.Content = append(out.Content, message.ContentBlock{Type: message.BlockThinking, Thinking: reasoning})
		}
		if m.Content != nil && *m.Content != "" {
			out.Content = append(out.Content, message.ContentBlock{Type: message.BlockText, Text: *m.Content})
		}
		for _, tc := range m.ToolCalls {
			out.Content = append(out.Content, message.ContentBlock{
				Type:  message.BlockToolUse,
				ID:    firstNonEmpty(tc.ID, newID("toolu_")),
				Name:  tc.Function.Name,
				Input: toolInput(tc.Function.Arguments),
			})
		}
		if len(m.ToolCalls) > 0 {
			finish = "tool_calls"
		}
	}
	out.StopReason = message.StringPtr(stopReason(finish))
	if resp.Usage != nil {
		out.Usage = model.Usage{InputTokens: resp.Usage.PromptTokens, OutputTokens: resp.Usage.CompletionTokens}
	}
	return out
}

// stopReason memetakan finish_reason OpenAI ke stop_reason Anthropic.
func stopReason(finish string) string {
	switch finish {
	case "length":
		return message.StopMaxTokens
	case "tool_calls", "function_call":
		return message.StopToolUse
	default:
		return message.StopEndTurn
	}
}

// toolInput memastikan argumen tool berupa objek JSON yang valid.
func toolInput(args string) json.RawMessage {
	args = strings.TrimSpace(args)
	if args == "" {
		return json.RawMessage("{}")
	}
	if json.Valid([]byte(args)) && strings.HasPrefix(args, "{") {
		return json.RawMessage(args)
	}
	raw, _ := json.Marshal(map[string]string{"raw_arguments": args})
	return raw
}

func messageID(id string) string {
	if id == "" {
		return newID("msg_")
	}
	return id
}

func newID(prefix string) string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
