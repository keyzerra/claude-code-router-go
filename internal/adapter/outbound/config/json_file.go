// Package config menyediakan adapter ConfigRepository berbasis file JSON.
//
// Formatnya sama dengan config.json Claude Code Router asli, sehingga file
// yang sudah ada bisa langsung dipakai (bagian yang di luar cakupan diabaikan).
package config

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// Nilai bawaan, sama dengan kode asli.
const (
	DefaultHost       = "127.0.0.1"
	DefaultPort       = 3456
	DefaultAPITimeout = 600_000 * time.Millisecond
)

// DefaultPath mengembalikan lokasi config bawaan: ~/.claude-code-router/config.json.
func DefaultPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "config.json"
	}
	return filepath.Join(home, ".claude-code-router", "config.json")
}

// fileDTO adalah bentuk JSON di file. DTO hanya hidup di adapter ini;
// setelah dibaca langsung diubah menjadi objek domain.
type fileDTO struct {
	Host         string        `json:"HOST"`
	Port         int           `json:"PORT"`
	APIKey       string        `json:"APIKEY"`
	APITimeoutMS int           `json:"API_TIMEOUT_MS"`
	Providers    []providerDTO `json:"Providers"`
	ProvidersAlt []providerDTO `json:"providers"` // kode asli menerima kedua penulisan
	Router       routerDTO     `json:"Router"`
}

type providerDTO struct {
	Name       string   `json:"name"`
	APIBaseURL string   `json:"api_base_url"`
	APIKey     string   `json:"api_key"`
	Models     []string `json:"models"`
	Format     string   `json:"format"` // tambahan ccr-go; kosong = "openai"
}

type routerDTO struct {
	Default              string `json:"default"`
	Background           string `json:"background"`
	Think                string `json:"think"`
	LongContext          string `json:"longContext"`
	LongContextThreshold int    `json:"longContextThreshold"`
	WebSearch            string `json:"webSearch"`
}

// JSONFileRepository membaca config dari file JSON.
type JSONFileRepository struct {
	path string
	log  *slog.Logger
}

var _ port.ConfigRepository = (*JSONFileRepository)(nil)

// NewJSONFileRepository membuat repository untuk file di path tertentu.
func NewJSONFileRepository(path string, log *slog.Logger) *JSONFileRepository {
	if log == nil {
		log = slog.Default()
	}
	return &JSONFileRepository{path: path, log: log}
}

// Load membaca, menginterpolasi env var, lalu membentuk objek domain.
func (r *JSONFileRepository) Load(_ context.Context) (*port.Config, error) {
	raw, err := os.ReadFile(r.path)
	if err != nil {
		return nil, fmt.Errorf("membaca config %s: %w", r.path, err)
	}
	dto, err := parse(raw)
	if err != nil {
		return nil, fmt.Errorf("config %s tidak valid: %w", r.path, err)
	}
	return r.toDomain(dto)
}

// parse mengurai JSON dan mengganti $VAR / ${VAR} dengan environment variable.
func parse(raw []byte) (fileDTO, error) {
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return fileDTO{}, err
	}
	interpolated, err := json.Marshal(interpolateEnv(generic))
	if err != nil {
		return fileDTO{}, err
	}
	var dto fileDTO
	if err := json.Unmarshal(interpolated, &dto); err != nil {
		return fileDTO{}, err
	}
	return dto, nil
}

var envPattern = regexp.MustCompile(`\$\{([^}]+)\}|\$([A-Z_][A-Z0-9_]*)`)

// interpolateEnv menelusuri semua nilai string. Variabel yang tidak ada
// dibiarkan apa adanya, sama seperti kode asli.
func interpolateEnv(v any) any {
	switch val := v.(type) {
	case string:
		return envPattern.ReplaceAllStringFunc(val, func(match string) string {
			sub := envPattern.FindStringSubmatch(match)
			name := sub[1]
			if name == "" {
				name = sub[2]
			}
			if env, ok := os.LookupEnv(name); ok {
				return env
			}
			return match
		})
	case []any:
		for i := range val {
			val[i] = interpolateEnv(val[i])
		}
		return val
	case map[string]any:
		for k := range val {
			val[k] = interpolateEnv(val[k])
		}
		return val
	default:
		return v
	}
}

// toDomain mengubah DTO menjadi Catalog, Policy, dan ServerSettings.
// Pemeriksaan aturan bisnis diserahkan ke ConfigDocument.Build (domain).
func (r *JSONFileRepository) toDomain(dto fileDTO) (*port.Config, error) {
	catalog, policy, err := dto.document().Build()
	if err != nil {
		return nil, err
	}
	return &port.Config{
		Server:  r.serverSettings(dto),
		Catalog: catalog,
		Policy:  policy,
	}, nil
}

// document mengubah DTO menjadi port.ConfigDocument.
func (dto fileDTO) document() *port.ConfigDocument {
	providerDTOs := dto.Providers
	if len(providerDTOs) == 0 {
		providerDTOs = dto.ProvidersAlt
	}
	doc := &port.ConfigDocument{
		Host:                 dto.Host,
		Port:                 dto.Port,
		APIKey:               dto.APIKey,
		APITimeoutMS:         dto.APITimeoutMS,
		LongContextThreshold: dto.Router.LongContextThreshold,
		Routes:               map[model.Scenario]string{},
	}
	for _, p := range providerDTOs {
		doc.Providers = append(doc.Providers, port.ProviderEntry{
			Name: p.Name, APIBaseURL: p.APIBaseURL, APIKey: p.APIKey, Models: p.Models, Format: p.Format,
		})
	}
	for scenario, value := range map[model.Scenario]string{
		model.ScenarioDefault:     dto.Router.Default,
		model.ScenarioBackground:  dto.Router.Background,
		model.ScenarioThink:       dto.Router.Think,
		model.ScenarioLongContext: dto.Router.LongContext,
		model.ScenarioWebSearch:   dto.Router.WebSearch,
	} {
		if value != "" {
			doc.Routes[scenario] = value
		}
	}
	return doc
}

func (r *JSONFileRepository) serverSettings(dto fileDTO) port.ServerSettings {
	s := port.ServerSettings{
		Host:       dto.Host,
		Port:       dto.Port,
		APIKey:     dto.APIKey,
		APITimeout: time.Duration(dto.APITimeoutMS) * time.Millisecond,
	}
	if s.Host == "" {
		s.Host = DefaultHost
	}
	// Tanpa API key, server hanya boleh diakses dari komputer sendiri.
	if s.APIKey == "" && s.Host != DefaultHost {
		r.log.Warn("APIKEY kosong, HOST dipaksa ke " + DefaultHost)
		s.Host = DefaultHost
	}
	if s.Port == 0 {
		s.Port = DefaultPort
	}
	if s.APITimeout <= 0 {
		s.APITimeout = DefaultAPITimeout
	}
	return s
}
