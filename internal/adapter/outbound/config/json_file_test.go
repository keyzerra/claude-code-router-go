package config

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
	"github.com/keyzerra/claude-code-router-go/internal/domain/provider"
	"github.com/keyzerra/claude-code-router-go/internal/domain/routing"
)

func load(t *testing.T, content string) (*JSONFileRepository, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	repo := NewJSONFileRepository(path, slog.New(slog.NewTextHandler(io.Discard, nil)))
	_, err := repo.Load(context.Background())
	return repo, err
}

func mustLoad(t *testing.T, content string) *JSONFileRepository {
	t.Helper()
	repo, err := load(t, content)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return repo
}

const valid = `{
  "HOST": "0.0.0.0", "PORT": 4000, "APIKEY": "rahasia", "API_TIMEOUT_MS": 5000,
  "Providers": [
    {"name": "deepseek", "api_base_url": "https://api.deepseek.com/chat/completions",
     "api_key": "$CCR_TEST_KEY", "models": ["deepseek-chat", "deepseek-reasoner"]},
    {"name": "ollama", "api_base_url": "http://localhost:11434/v1/chat/completions",
     "api_key": "pre-${CCR_TEST_KEY}-post", "models": ["qwen"]}
  ],
  "Router": {"default": "deepseek,deepseek-chat", "think": "deepseek,deepseek-reasoner",
             "background": "ollama,qwen", "longContextThreshold": 1234}
}`

func TestLoadValidConfig(t *testing.T) {
	t.Setenv("CCR_TEST_KEY", "sk-dari-env")
	repo := mustLoad(t, valid)
	cfg, _ := repo.Load(context.Background())

	if s := cfg.Server; s.Host != "0.0.0.0" || s.Port != 4000 || s.APIKey != "rahasia" || s.APITimeout != 5*time.Second {
		t.Fatalf("server settings salah: %+v", s)
	}
	p, m, err := cfg.Catalog.Resolve(model.ModelRef{Provider: "deepseek", Model: "deepseek-chat"})
	if err != nil || m != "deepseek-chat" {
		t.Fatalf("Resolve: %v", err)
	}
	if p.APIKey != "sk-dari-env" {
		t.Fatalf("$VAR tidak diinterpolasi: %q", p.APIKey)
	}
	ollama, _, _ := cfg.Catalog.Resolve(model.ModelRef{Provider: "ollama", Model: "qwen"})
	if ollama.APIKey != "pre-sk-dari-env-post" {
		t.Fatalf("${VAR} tidak diinterpolasi: %q", ollama.APIKey)
	}
	if ref, ok := cfg.Policy.Route(model.ScenarioThink); !ok || ref.Model != "deepseek-reasoner" {
		t.Fatalf("route think salah: %v", ref)
	}
	if cfg.Policy.LongContextThreshold() != 1234 {
		t.Fatalf("ambang salah: %d", cfg.Policy.LongContextThreshold())
	}
}

func TestMissingEnvVarIsKept(t *testing.T) {
	repo := mustLoad(t, `{"Providers":[{"name":"p","api_base_url":"http://a","api_key":"$CCR_TIDAK_ADA_123","models":["m"]}],
		"Router":{"default":"p,m"}}`)
	cfg, _ := repo.Load(context.Background())
	p, _, _ := cfg.Catalog.Resolve(model.ModelRef{Provider: "p", Model: "m"})
	if p.APIKey != "$CCR_TIDAK_ADA_123" {
		t.Fatalf("variabel yang tidak ada harus dibiarkan, dapat %q", p.APIKey)
	}
}

func TestDefaultsAndHostForcing(t *testing.T) {
	repo := mustLoad(t, `{"HOST":"0.0.0.0","providers":[{"name":"p","api_base_url":"http://a","api_key":"k","models":["m"]}],
		"Router":{"default":"p,m"}}`)
	cfg, _ := repo.Load(context.Background())
	s := cfg.Server
	if s.Host != DefaultHost {
		t.Fatalf("tanpa APIKEY host harus %s, dapat %s", DefaultHost, s.Host)
	}
	if s.Port != DefaultPort || s.APITimeout != DefaultAPITimeout {
		t.Fatalf("nilai bawaan salah: %+v", s)
	}
	if cfg.Policy.LongContextThreshold() != routing.DefaultLongContextThreshold {
		t.Fatalf("ambang bawaan salah")
	}
}

func TestInvalidConfigs(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantErr error
	}{
		{"provider tanpa api_key", `{"Providers":[{"name":"p","api_base_url":"http://a","models":["m"]}],"Router":{"default":"p,m"}}`, provider.ErrInvalidProvider},
		{"nama provider ganda", `{"Providers":[{"name":"p","api_base_url":"http://a","api_key":"k","models":["m"]},{"name":"P","api_base_url":"http://b","api_key":"k","models":["n"]}],"Router":{"default":"p,m"}}`, provider.ErrDuplicateProvider},
		{"tanpa route default", `{"Providers":[{"name":"p","api_base_url":"http://a","api_key":"k","models":["m"]}],"Router":{}}`, routing.ErrMissingDefaultRoute},
		{"route ke model tak terdaftar", `{"Providers":[{"name":"p","api_base_url":"http://a","api_key":"k","models":["m"]}],"Router":{"default":"p,x"}}`, routing.ErrRouteNotInCatalog},
		{"route tanpa koma", `{"Providers":[{"name":"p","api_base_url":"http://a","api_key":"k","models":["m"]}],"Router":{"default":"m"}}`, model.ErrInvalidModelRef},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := load(t, tt.content); !errors.Is(err, tt.wantErr) {
				t.Fatalf("ingin %v, dapat %v", tt.wantErr, err)
			}
		})
	}
	if _, err := load(t, `{bukan json`); err == nil {
		t.Fatal("JSON rusak harus error")
	}
	repo := NewJSONFileRepository(filepath.Join(t.TempDir(), "tidak-ada.json"), nil)
	if _, err := repo.Load(context.Background()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file tidak ada harus error ErrNotExist, dapat %v", err)
	}
}

func TestExampleConfigIsValid(t *testing.T) {
	repo := NewJSONFileRepository(filepath.Join("..", "..", "..", "..", "config.example.json"), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, err := repo.Load(context.Background()); err != nil {
		t.Fatalf("config.example.json harus valid: %v", err)
	}
}
