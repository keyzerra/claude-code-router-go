// Package port berisi kontrak (interface) antara inti aplikasi dan dunia luar.
package port

import (
	"context"
	"iter"

	"github.com/keyzerra/claude-code-router-go/internal/domain/message"
	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
)

// MessageService adalah port masuk (driving port).
// Diimplementasikan oleh application, dipanggil oleh adapter HTTP.
type MessageService interface {
	// Handle memproses permintaan biasa (non-streaming).
	Handle(ctx context.Context, req *message.Request) (*message.Response, error)

	// Stream memproses permintaan streaming. Event dikirim satu per satu;
	// error dikirim lewat iterator yang sama.
	Stream(ctx context.Context, req *message.Request) iter.Seq2[message.StreamEvent, error]

	// CountTokens menghitung perkiraan token sebuah permintaan
	// (dipakai endpoint /v1/messages/count_tokens).
	CountTokens(ctx context.Context, req *message.Request) model.TokenCount
}

// ConfigService adalah use case pengelolaan konfigurasi (dipakai CLI).
// Setiap perubahan diperiksa oleh aturan domain sebelum disimpan, sehingga
// config yang tersimpan selalu bisa dipakai untuk menjalankan server.
type ConfigService interface {
	Path() string
	Exists() bool
	// Current mengembalikan config saat ini, atau config kosong berisi nilai
	// bawaan bila file belum ada.
	Current(ctx context.Context) (*ConfigDocument, error)
	NormalizeBaseURL(raw string) string
	DiscoverModels(ctx context.Context, baseURL, apiKey string) ([]string, error)
	// SaveProvider menambah provider baru atau mengganti yang sudah ada
	// (berdasarkan nama). Bila APIKey diisi, key disimpan di SecretStore dan
	// config hanya berisi rujukannya. Routes ikut disimpan bila tidak kosong.
	SaveProvider(ctx context.Context, in ProviderInput, routes map[model.Scenario]string) error
	RemoveProvider(ctx context.Context, name string) error
	SetRoutes(ctx context.Context, routes map[model.Scenario]string) error
	SetServer(ctx context.Context, port int, apiKey string) error
	Check(ctx context.Context) (*CheckReport, error)
}

// ProviderInput adalah data provider yang diisi pengguna.
type ProviderInput struct {
	Name    string
	BaseURL string
	APIKey  string // nilai asli; kosong = pertahankan key lama
	Models  []string
}

// CheckReport adalah hasil pemeriksaan koneksi ke semua provider.
type CheckReport struct {
	Providers []ProviderCheck
	// Hasil mengirim satu pesan uji ke model route default.
	DefaultRoute string
	Reply        string
	ReplyErr     error
}

// ProviderCheck adalah hasil pemeriksaan satu provider.
type ProviderCheck struct {
	Name          string
	ModelsFound   int      // jumlah model yang dilaporkan provider
	MissingModels []string // model di config yang tidak ada di daftar provider
	Err           error    // error saat meminta daftar model
}
