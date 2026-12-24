package openai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// chatPath adalah akhiran URL endpoint Chat Completions.
const chatPath = "/chat/completions"

// Discovery mengimplementasikan port.ProviderDiscovery untuk provider
// berformat OpenAI.
type Discovery struct {
	http *http.Client
}

var _ port.ProviderDiscovery = (*Discovery)(nil)

// NewDiscovery membuat Discovery dengan HTTP client tertentu.
func NewDiscovery(httpClient *http.Client) *Discovery {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Discovery{http: httpClient}
}

// NormalizeBaseURL melengkapi URL menjadi endpoint Chat Completions.
// Contoh: "https://api.tagflow-ai.com/v1/" menjadi
// "https://api.tagflow-ai.com/v1/chat/completions".
func (d *Discovery) NormalizeBaseURL(raw string) string {
	u := strings.TrimRight(strings.TrimSpace(raw), "/")
	if u == "" || strings.HasSuffix(u, chatPath) {
		return u
	}
	return u + chatPath
}

// modelsURL mengubah URL endpoint chat menjadi URL daftar model.
func modelsURL(chatURL string) string {
	return strings.TrimSuffix(strings.TrimRight(chatURL, "/"), chatPath) + "/models"
}

// ListModels memanggil GET /models. Tidak semua provider menyediakannya;
// pemanggil sebaiknya menyediakan cara memasukkan nama model secara manual.
func (d *Discovery) ListModels(ctx context.Context, baseURL, apiKey string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsURL(d.NormalizeBaseURL(baseURL)), nil)
	if err != nil {
		return nil, err
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := d.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tidak bisa menghubungi provider: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("provider membalas status %d: %s", resp.StatusCode, truncate(string(body), 200))
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, fmt.Errorf("balasan daftar model tidak dikenali: %w", err)
	}
	models := make([]string, 0, len(list.Data))
	for _, m := range list.Data {
		if m.ID != "" {
			models = append(models, m.ID)
		}
	}
	if len(models) == 0 {
		return nil, fmt.Errorf("provider tidak melaporkan model apa pun")
	}
	return models, nil
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
