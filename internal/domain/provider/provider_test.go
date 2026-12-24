package provider

import (
	"errors"
	"testing"

	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
)

func mustProvider(t *testing.T, name string, models ...string) Provider {
	t.Helper()
	p, err := NewProvider(name, "https://api.contoh.id/v1/chat/completions", "kunci", models, "")
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	return p
}

func TestNewProviderValidation(t *testing.T) {
	tests := []struct {
		name, url, key string
		models         []string
	}{
		{"", "https://a.id", "k", []string{"m"}},      // nama kosong
		{"p", "bukan-url", "k", []string{"m"}},        // URL tidak valid
		{"p", "ftp://a.id", "k", []string{"m"}},       // skema bukan http/https
		{"p", "https://a.id", "", []string{"m"}},      // api key kosong
		{"p", "https://a.id", "k", nil},               // tanpa model
		{"p", "https://a.id", "k", []string{" ", ""}}, // model kosong semua
	}
	for _, tt := range tests {
		if _, err := NewProvider(tt.name, tt.url, tt.key, tt.models, ""); !errors.Is(err, ErrInvalidProvider) {
			t.Errorf("%+v: ingin ErrInvalidProvider, dapat %v", tt, err)
		}
	}
	p, err := NewProvider(" ollama ", "http://localhost:11434/v1/chat/completions", "ollama", []string{" qwen "}, "")
	if err != nil {
		t.Fatalf("provider valid ditolak: %v", err)
	}
	if p.Name != "ollama" || p.Models[0] != "qwen" || p.Format != FormatOpenAI {
		t.Fatalf("normalisasi salah: %+v", p)
	}
}

func TestCatalogRejectsDuplicateNames(t *testing.T) {
	_, err := NewCatalog(mustProvider(t, "OpenRouter", "a"), mustProvider(t, "openrouter", "b"))
	if !errors.Is(err, ErrDuplicateProvider) {
		t.Fatalf("ingin ErrDuplicateProvider, dapat %v", err)
	}
}

func TestCatalogResolveIsCaseInsensitive(t *testing.T) {
	c, err := NewCatalog(mustProvider(t, "Mock-Pintar", "model-nalar"))
	if err != nil {
		t.Fatal(err)
	}
	p, m, err := c.Resolve(model.ModelRef{Provider: "MOCK-PINTAR", Model: "Model-Nalar"})
	if err != nil {
		t.Fatalf("pencarian harus tidak peka huruf besar/kecil: %v", err)
	}
	if p.Name != "Mock-Pintar" || m != "model-nalar" {
		t.Fatalf("harus mengembalikan penulisan resmi, dapat %s %s", p.Name, m)
	}
	canon, ok := c.Canonical(model.ModelRef{Provider: "mock-pintar", Model: "MODEL-NALAR"})
	if !ok || canon.String() != "Mock-Pintar,model-nalar" {
		t.Fatalf("Canonical salah: %v %v", canon, ok)
	}
}

func TestCatalogResolveErrors(t *testing.T) {
	c, _ := NewCatalog(mustProvider(t, "a", "m1"))
	if _, _, err := c.Resolve(model.ModelRef{Provider: "x", Model: "m1"}); !errors.Is(err, ErrUnknownProvider) {
		t.Errorf("ingin ErrUnknownProvider, dapat %v", err)
	}
	if _, _, err := c.Resolve(model.ModelRef{Provider: "a", Model: "x"}); !errors.Is(err, ErrUnknownModel) {
		t.Errorf("ingin ErrUnknownModel, dapat %v", err)
	}
	if c.Contains(model.ModelRef{Provider: "a", Model: "x"}) {
		t.Error("Contains harus false")
	}
	list := c.Providers()
	list[0].Name = "diubah"
	if c.Providers()[0].Name != "a" {
		t.Error("Providers harus mengembalikan salinan")
	}
}
