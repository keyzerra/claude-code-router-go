package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"iter"
	"net/http"

	"github.com/keyzerra/claude-code-router-go/internal/domain/message"
	"github.com/keyzerra/claude-code-router-go/internal/domain/provider"
	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// maxErrorBody membatasi isi pesan error provider yang dibaca.
const maxErrorBody = 64 * 1024

// Client adalah adapter LLMClient untuk API OpenAI-compatible.
type Client struct {
	http *http.Client
}

var _ port.LLMClient = (*Client)(nil)

// NewClient membuat klien. httpClient boleh nil (memakai http.DefaultClient).
func NewClient(httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Client{http: httpClient}
}

// Complete mengirim permintaan non-streaming.
func (c *Client) Complete(ctx context.Context, p provider.Provider, modelName string, req *message.Request) (*message.Response, error) {
	resp, err := c.post(ctx, p, modelName, toChatRequest(req, modelName, false))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("balasan provider %s tidak valid: %w", p.Name, err)
	}
	return fromChatResponse(out, modelName), nil
}

// Stream mengirim permintaan streaming dan menerjemahkan event-nya.
func (c *Client) Stream(ctx context.Context, p provider.Provider, modelName string, req *message.Request) iter.Seq2[message.StreamEvent, error] {
	return func(yield func(message.StreamEvent, error) bool) {
		resp, err := c.post(ctx, p, modelName, toChatRequest(req, modelName, true))
		if err != nil {
			yield(message.StreamEvent{}, err)
			return
		}
		defer resp.Body.Close()
		if err := newStreamTranslator(modelName, yield).run(resp.Body); err != nil {
			yield(message.StreamEvent{}, err)
		}
	}
}

// post mengirim body JSON ke provider. Status selain 2xx menjadi port.ProviderError.
func (c *Client) post(ctx context.Context, p provider.Provider, modelName string, body chatRequest) (*http.Response, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.BaseURL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.APIKey)
	if body.Stream {
		httpReq.Header.Set("Accept", "text/event-stream")
	}

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("menghubungi provider %s: %w", p.Name, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		defer resp.Body.Close()
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		return nil, &port.ProviderError{Provider: p.Name, Model: modelName, Status: resp.StatusCode, Body: string(errBody)}
	}
	return resp, nil
}
