package application

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/keyzerra/claude-code-router-go/internal/domain/message"
	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// Nilai bawaan untuk config baru (sama dengan nilai bawaan adapter config).
const (
	DefaultHost         = "127.0.0.1"
	DefaultPort         = 3456
	DefaultAPITimeoutMS = 600_000
)

// ErrNoConfig dikembalikan bila config belum dibuat.
var ErrNoConfig = errors.New("config belum ada, jalankan `ccrgo init` terlebih dahulu")

// ConfigService mengimplementasikan port.ConfigService.
//
// Pola setiap perubahan: baca config → ubah salinannya → periksa dengan
// aturan domain (ConfigDocument.Build) → simpan. Aturan bisnis tidak ditulis
// ulang di sini; semuanya tetap milik domain.
type ConfigService struct {
	store     port.ConfigStore
	secrets   port.SecretStore
	discovery port.ProviderDiscovery
	llm       port.LLMClient
}

var _ port.ConfigService = (*ConfigService)(nil)

// NewConfigService merangkai use case pengelolaan config.
func NewConfigService(store port.ConfigStore, secrets port.SecretStore, discovery port.ProviderDiscovery, llm port.LLMClient) *ConfigService {
	return &ConfigService{store: store, secrets: secrets, discovery: discovery, llm: llm}
}

// Path mengembalikan lokasi file config.
func (s *ConfigService) Path() string { return s.store.Path() }

// Exists bernilai true bila file config sudah ada.
func (s *ConfigService) Exists() bool { return s.store.Exists() }

// Current mengembalikan config saat ini, atau config baru berisi nilai bawaan.
func (s *ConfigService) Current(ctx context.Context) (*port.ConfigDocument, error) {
	if !s.store.Exists() {
		return &port.ConfigDocument{
			Host:         DefaultHost,
			Port:         DefaultPort,
			APITimeoutMS: DefaultAPITimeoutMS,
			Routes:       map[model.Scenario]string{},
		}, nil
	}
	doc, err := s.store.Read(ctx)
	if err != nil {
		return nil, err
	}
	if doc.Port == 0 {
		doc.Port = DefaultPort
	}
	if doc.Routes == nil {
		doc.Routes = map[model.Scenario]string{}
	}
	return doc, nil
}

// NormalizeBaseURL melengkapi URL provider (diserahkan ke adapter, karena
// bentuk URL endpoint adalah pengetahuan tentang format API provider).
func (s *ConfigService) NormalizeBaseURL(raw string) string {
	return s.discovery.NormalizeBaseURL(strings.TrimSpace(raw))
}

// DiscoverModels meminta daftar model ke provider, diurutkan menurut abjad.
func (s *ConfigService) DiscoverModels(ctx context.Context, baseURL, apiKey string) ([]string, error) {
	models, err := s.discovery.ListModels(ctx, s.NormalizeBaseURL(baseURL), s.secrets.Expand(apiKey))
	if err != nil {
		return nil, err
	}
	slices.Sort(models)
	return slices.Compact(models), nil
}

// SaveProvider menambah atau mengganti provider, beserta route bila diberikan.
func (s *ConfigService) SaveProvider(ctx context.Context, in port.ProviderInput, routes map[model.Scenario]string) error {
	doc, err := s.Current(ctx)
	if err != nil {
		return err
	}
	next := doc.Clone()

	entry := port.ProviderEntry{
		Name:       strings.TrimSpace(in.Name),
		APIBaseURL: s.NormalizeBaseURL(in.BaseURL),
		Models:     in.Models,
	}
	old, i, exists := next.Provider(entry.Name)
	if exists {
		entry.APIKey, entry.Format = old.APIKey, old.Format
	}
	secretName := ""
	if key := strings.TrimSpace(in.APIKey); key != "" {
		secretName = SecretName(entry.Name)
		entry.APIKey = "$" + secretName
	}
	if exists {
		next.Providers[i] = entry
	} else {
		next.Providers = append(next.Providers, entry)
	}
	mergeRoutes(next, routes)

	if _, _, err := next.Build(); err != nil {
		return err
	}
	if secretName != "" {
		if err := s.secrets.Set(secretName, strings.TrimSpace(in.APIKey)); err != nil {
			return fmt.Errorf("menyimpan API key: %w", err)
		}
	}
	return s.store.Write(ctx, next)
}

// RemoveProvider menghapus provider yang tidak dipakai route mana pun.
func (s *ConfigService) RemoveProvider(ctx context.Context, name string) error {
	doc, err := s.existing(ctx)
	if err != nil {
		return err
	}
	_, i, ok := doc.Provider(name)
	if !ok {
		return fmt.Errorf("provider %q tidak ada di config", name)
	}
	var usedBy []string
	for _, scenario := range model.ConfigurableScenarios {
		if ref, err := model.ParseModelRef(doc.Routes[scenario]); err == nil && strings.EqualFold(ref.Provider, name) {
			usedBy = append(usedBy, string(scenario))
		}
	}
	if len(usedBy) > 0 {
		return fmt.Errorf("provider %q masih dipakai route %s; ubah route-nya dulu", name, strings.Join(usedBy, ", "))
	}
	next := doc.Clone()
	next.Providers = slices.Delete(next.Providers, i, i+1)
	if _, _, err := next.Build(); err != nil {
		return err
	}
	return s.store.Write(ctx, next)
}

// SetRoutes mengubah route. Nilai kosong menghapus route tersebut.
func (s *ConfigService) SetRoutes(ctx context.Context, routes map[model.Scenario]string) error {
	doc, err := s.existing(ctx)
	if err != nil {
		return err
	}
	next := doc.Clone()
	mergeRoutes(next, routes)
	if _, _, err := next.Build(); err != nil {
		return err
	}
	return s.store.Write(ctx, next)
}

// SetServer mengubah port server dan APIKEY yang harus dikirim client.
func (s *ConfigService) SetServer(ctx context.Context, port int, apiKey string) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("port %d tidak valid (1–65535)", port)
	}
	doc, err := s.existing(ctx)
	if err != nil {
		return err
	}
	next := doc.Clone()
	next.Port, next.APIKey = port, strings.TrimSpace(apiKey)
	if _, _, err := next.Build(); err != nil {
		return err
	}
	return s.store.Write(ctx, next)
}

// Check memeriksa setiap provider (daftar model) lalu mengirim satu pesan
// uji ke model route default lewat LLMClient yang sama dengan server.
func (s *ConfigService) Check(ctx context.Context) (*port.CheckReport, error) {
	doc, err := s.existing(ctx)
	if err != nil {
		return nil, err
	}
	resolved := doc.Clone()
	for i := range resolved.Providers {
		resolved.Providers[i].APIKey = s.secrets.Expand(resolved.Providers[i].APIKey)
	}
	catalog, policy, err := resolved.Build()
	if err != nil {
		return nil, err
	}

	report := &port.CheckReport{}
	for _, p := range resolved.Providers {
		pc := port.ProviderCheck{Name: p.Name}
		available, err := s.discovery.ListModels(ctx, p.APIBaseURL, p.APIKey)
		if err != nil {
			pc.Err = err
		} else {
			pc.ModelsFound = len(available)
			for _, m := range p.Models {
				if !slices.ContainsFunc(available, func(a string) bool { return strings.EqualFold(a, m) }) {
					pc.MissingModels = append(pc.MissingModels, m)
				}
			}
		}
		report.Providers = append(report.Providers, pc)
	}

	ref := policy.Default()
	report.DefaultRoute = ref.String()
	prov, modelName, err := catalog.Resolve(ref)
	if err != nil {
		report.ReplyErr = err
		return report, nil
	}
	resp, err := s.llm.Complete(ctx, prov, modelName, &message.Request{
		Model:     modelName,
		MaxTokens: 2048, // model penalaran butuh ruang untuk berpikir dulu
		Messages: []message.Message{{
			Role:    "user",
			Content: message.Content{{Type: message.BlockText, Text: "Balas dengan satu kata saja: halo"}},
		}},
	})
	if err != nil {
		report.ReplyErr = err
		return report, nil
	}
	var text []string
	for _, b := range resp.Content {
		if b.Type == message.BlockText {
			text = append(text, strings.TrimSpace(b.Text))
		}
	}
	report.Reply = strings.TrimSpace(strings.Join(text, " "))
	return report, nil
}

// existing membaca config dan menolak bila file belum ada.
func (s *ConfigService) existing(ctx context.Context) (*port.ConfigDocument, error) {
	if !s.store.Exists() {
		return nil, ErrNoConfig
	}
	return s.Current(ctx)
}

func mergeRoutes(doc *port.ConfigDocument, routes map[model.Scenario]string) {
	for scenario, value := range routes {
		if value = strings.TrimSpace(value); value == "" {
			delete(doc.Routes, scenario)
		} else {
			doc.Routes[scenario] = value
		}
	}
}

// SecretName membentuk nama variabel untuk API key sebuah provider,
// misalnya "tagflow" menjadi "TAGFLOW_API_KEY".
func SecretName(provider string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(provider)) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	name := strings.Trim(b.String(), "_")
	if name == "" || (name[0] >= '0' && name[0] <= '9') {
		name = "P_" + name
	}
	return name + "_API_KEY"
}
