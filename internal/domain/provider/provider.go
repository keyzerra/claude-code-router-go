// Package provider adalah bounded context Provider Catalog:
// daftar provider LLM yang terdaftar beserta modelnya.
package provider

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
)

// Format adalah format API yang dipakai sebuah provider.
type Format string

// FormatOpenAI adalah format OpenAI Chat Completions, dipakai oleh OpenAI,
// OpenRouter, DeepSeek, Groq, Ollama, dan banyak provider lain.
const FormatOpenAI Format = "openai"

// Error domain Provider Catalog.
var (
	ErrInvalidProvider   = errors.New("provider tidak valid")
	ErrDuplicateProvider = errors.New("nama provider sudah dipakai")
	ErrUnknownProvider   = errors.New("provider tidak terdaftar")
	ErrUnknownModel      = errors.New("model tidak terdaftar pada provider")
)

// Provider adalah layanan LLM pihak luar (entity, identitas = Name).
type Provider struct {
	Name    string
	BaseURL string
	APIKey  string
	Models  []string
	Format  Format
}

// NewProvider membuat Provider dan memeriksa invariant-nya:
// nama, base URL (http/https), API key, dan minimal satu model wajib ada.
func NewProvider(name, baseURL, apiKey string, models []string, format Format) (Provider, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Provider{}, fmt.Errorf("%w: nama wajib diisi", ErrInvalidProvider)
	}
	u, err := url.Parse(baseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Provider{}, fmt.Errorf("%w: %s: api_base_url harus URL http/https yang valid", ErrInvalidProvider, name)
	}
	if strings.TrimSpace(apiKey) == "" {
		return Provider{}, fmt.Errorf("%w: %s: api_key wajib diisi", ErrInvalidProvider, name)
	}
	var cleaned []string
	for _, m := range models {
		if m = strings.TrimSpace(m); m != "" {
			cleaned = append(cleaned, m)
		}
	}
	if len(cleaned) == 0 {
		return Provider{}, fmt.Errorf("%w: %s: minimal satu model", ErrInvalidProvider, name)
	}
	if format == "" {
		format = FormatOpenAI
	}
	return Provider{Name: name, BaseURL: baseURL, APIKey: apiKey, Models: cleaned, Format: format}, nil
}

// findModel mencari model tanpa peduli huruf besar/kecil dan
// mengembalikan penulisan resmi dari config.
func (p Provider) findModel(name string) (string, bool) {
	for _, m := range p.Models {
		if strings.EqualFold(m, name) {
			return m, true
		}
	}
	return "", false
}

// Catalog adalah aggregate berisi semua provider yang terdaftar.
type Catalog struct {
	providers []Provider
	byName    map[string]int // kunci: nama huruf kecil
}

// NewCatalog membuat katalog dan memastikan nama provider unik
// (tanpa peduli huruf besar/kecil).
func NewCatalog(providers ...Provider) (*Catalog, error) {
	c := &Catalog{byName: make(map[string]int, len(providers))}
	for _, p := range providers {
		key := strings.ToLower(p.Name)
		if _, exists := c.byName[key]; exists {
			return nil, fmt.Errorf("%w: %s", ErrDuplicateProvider, p.Name)
		}
		c.byName[key] = len(c.providers)
		c.providers = append(c.providers, p)
	}
	return c, nil
}

// Resolve mencari provider untuk sebuah ModelRef (tidak peka huruf
// besar/kecil). Mengembalikan provider dan nama model sesuai penulisan di config.
func (c *Catalog) Resolve(ref model.ModelRef) (Provider, string, error) {
	i, ok := c.byName[strings.ToLower(ref.Provider)]
	if !ok {
		return Provider{}, "", fmt.Errorf("%w: %s", ErrUnknownProvider, ref.Provider)
	}
	p := c.providers[i]
	m, ok := p.findModel(ref.Model)
	if !ok {
		return Provider{}, "", fmt.Errorf("%w: %s", ErrUnknownModel, ref)
	}
	return p, m, nil
}

// Contains bernilai true bila ModelRef terdaftar di katalog.
func (c *Catalog) Contains(ref model.ModelRef) bool {
	_, _, err := c.Resolve(ref)
	return err == nil
}

// Canonical mengembalikan ModelRef dengan penulisan resmi dari config
// (misalnya "MOCK-PINTAR,Model-Nalar" menjadi "Mock-Pintar,model-nalar").
func (c *Catalog) Canonical(ref model.ModelRef) (model.ModelRef, bool) {
	p, m, err := c.Resolve(ref)
	if err != nil {
		return model.ModelRef{}, false
	}
	return model.ModelRef{Provider: p.Name, Model: m}, true
}

// Providers mengembalikan salinan daftar provider.
func (c *Catalog) Providers() []Provider {
	out := make([]Provider, len(c.providers))
	copy(out, c.providers)
	return out
}
