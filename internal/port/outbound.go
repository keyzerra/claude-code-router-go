package port

import (
	"context"
	"fmt"
	"iter"
	"time"

	"github.com/keyzerra/claude-code-router-go/internal/domain/message"
	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
	"github.com/keyzerra/claude-code-router-go/internal/domain/provider"
	"github.com/keyzerra/claude-code-router-go/internal/domain/routing"
)

// LLMClient mengirim permintaan ke provider LLM (port keluar).
// Penerjemahan format (Anti-Corruption Layer) terjadi DI DALAM adapter.
type LLMClient interface {
	Complete(ctx context.Context, p provider.Provider, model string, req *message.Request) (*message.Response, error)
	Stream(ctx context.Context, p provider.Provider, model string, req *message.Request) iter.Seq2[message.StreamEvent, error]
}

// SessionUsageStore menyimpan usage token terakhir tiap sesi.
type SessionUsageStore interface {
	Get(id model.SessionID) (model.Usage, bool)
	Put(id model.SessionID, u model.Usage)
}

// TokenCounter menghitung perkiraan token sebuah permintaan.
type TokenCounter interface {
	Count(req *message.Request) model.TokenCount
}

// ConfigRepository memuat konfigurasi saat aplikasi mulai.
type ConfigRepository interface {
	Load(ctx context.Context) (*Config, error)
}

// ServerSettings adalah pengaturan server HTTP.
type ServerSettings struct {
	Host       string
	Port       int
	APIKey     string
	APITimeout time.Duration
}

// Config adalah hasil pemuatan konfigurasi, sudah dalam bentuk objek domain.
type Config struct {
	Server  ServerSettings
	Catalog *provider.Catalog
	Policy  routing.Policy
}

// ProviderError menandakan provider membalas dengan status error.
// Didefinisikan di port agar adapter HTTP bisa mengenalinya tanpa
// bergantung pada adapter LLM tertentu.
type ProviderError struct {
	Provider string
	Model    string
	Status   int
	Body     string
}

func (e *ProviderError) Error() string {
	return fmt.Sprintf("provider %s (model %s) membalas status %d: %s", e.Provider, e.Model, e.Status, e.Body)
}

// ConfigStore membaca dan menulis file config dalam bentuk ConfigDocument
// (dipakai CLI untuk mengubah konfigurasi).
type ConfigStore interface {
	Path() string
	Exists() bool
	Read(ctx context.Context) (*ConfigDocument, error)
	Write(ctx context.Context, doc *ConfigDocument) error
}

// SecretStore menyimpan rahasia (API key provider) di luar file config,
// lalu config cukup merujuknya sebagai "$NAMA_VARIABEL".
type SecretStore interface {
	Path() string
	Set(name, value string) error
	// Expand mengganti $VAR / ${VAR} di s dengan nilai rahasianya.
	Expand(s string) string
}

// ProviderDiscovery mengenali provider sebelum didaftarkan.
type ProviderDiscovery interface {
	// NormalizeBaseURL melengkapi URL yang diketik pengguna menjadi URL
	// endpoint chat (misalnya ".../v1" menjadi ".../v1/chat/completions").
	NormalizeBaseURL(raw string) string
	// ListModels meminta daftar model yang tersedia di provider.
	ListModels(ctx context.Context, baseURL, apiKey string) ([]string, error)
}
