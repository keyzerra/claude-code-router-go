package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/keyzerra/claude-code-router-go/internal/domain/message"
	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
	"github.com/keyzerra/claude-code-router-go/internal/domain/provider"
	"github.com/keyzerra/claude-code-router-go/internal/domain/routing"
	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// --- fakes ---

type memConfigStore struct {
	doc    *port.ConfigDocument
	writes int
}

func (s *memConfigStore) Path() string { return "/tmp/config.json" }
func (s *memConfigStore) Exists() bool { return s.doc != nil }
func (s *memConfigStore) Read(context.Context) (*port.ConfigDocument, error) {
	return s.doc.Clone(), nil
}
func (s *memConfigStore) Write(_ context.Context, d *port.ConfigDocument) error {
	s.doc = d.Clone()
	s.writes++
	return nil
}

type memSecrets map[string]string

func (m memSecrets) Path() string             { return "/tmp/.env" }
func (m memSecrets) Set(name, v string) error { m[name] = v; return nil }
func (m memSecrets) Expand(s string) string {
	if v, ok := m[strings.TrimPrefix(s, "$")]; ok && strings.HasPrefix(s, "$") {
		return v
	}
	return s
}

type fakeDiscovery struct {
	models []string
	err    error
	gotURL string
	gotKey string
}

func (d *fakeDiscovery) NormalizeBaseURL(raw string) string {
	if strings.HasSuffix(raw, "/chat/completions") {
		return raw
	}
	return strings.TrimRight(raw, "/") + "/chat/completions"
}

func (d *fakeDiscovery) ListModels(_ context.Context, url, key string) ([]string, error) {
	d.gotURL, d.gotKey = url, key
	return d.models, d.err
}

// keyLLM mencatat API key yang dipakai, untuk memastikan rujukan $VAR diganti.
type keyLLM struct {
	fakeLLM
	gotKey string
}

func (k *keyLLM) Complete(ctx context.Context, p provider.Provider, m string, req *message.Request) (*message.Response, error) {
	k.gotKey = p.APIKey
	return k.fakeLLM.Complete(ctx, p, m, req)
}

func newConfigSvc(doc *port.ConfigDocument) (*ConfigService, *memConfigStore, memSecrets, *fakeDiscovery, *keyLLM) {
	store := &memConfigStore{doc: doc}
	secrets := memSecrets{}
	disc := &fakeDiscovery{models: []string{"m-b", "m-a", "m-a"}}
	llm := &keyLLM{fakeLLM: fakeLLM{resp: &message.Response{Content: message.Content{{Type: message.BlockText, Text: " Halo "}}}}}
	return NewConfigService(store, secrets, disc, llm), store, secrets, disc, llm
}

func tagflowDoc() *port.ConfigDocument {
	return &port.ConfigDocument{
		Port: 3456,
		Providers: []port.ProviderEntry{{
			Name: "tagflow", APIBaseURL: "https://x.test/v1/chat/completions",
			APIKey: "$TAGFLOW_API_KEY", Models: []string{"m1", "m2"},
		}},
		Routes: map[model.Scenario]string{model.ScenarioDefault: "tagflow,m1", model.ScenarioThink: "tagflow,m2"},
	}
}

// --- tests ---

func TestSecretName(t *testing.T) {
	for in, want := range map[string]string{
		"tagflow":     "TAGFLOW_API_KEY",
		"Open Router": "OPEN_ROUTER_API_KEY",
		"deep-seek.1": "DEEP_SEEK_1_API_KEY",
		"9router":     "P_9ROUTER_API_KEY",
	} {
		if got := SecretName(in); got != want {
			t.Errorf("SecretName(%q) = %q, mau %q", in, got, want)
		}
	}
}

func TestCurrentWithoutConfigGivesDefaults(t *testing.T) {
	svc, _, _, _, _ := newConfigSvc(nil)
	doc, err := svc.Current(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if doc.Port != DefaultPort || doc.Host != DefaultHost || doc.Routes == nil {
		t.Errorf("nilai bawaan salah: %+v", doc)
	}
}

func TestSaveProviderNewConfigStoresKeyOutsideConfig(t *testing.T) {
	svc, store, secrets, _, _ := newConfigSvc(nil)
	err := svc.SaveProvider(context.Background(),
		port.ProviderInput{Name: "tagflow", BaseURL: "https://x.test/v1/", APIKey: "rahasia-123", Models: []string{"m1"}},
		map[model.Scenario]string{model.ScenarioDefault: "tagflow,m1", model.ScenarioBackground: ""})
	if err != nil {
		t.Fatal(err)
	}
	p := store.doc.Providers[0]
	if p.APIKey != "$TAGFLOW_API_KEY" {
		t.Errorf("config harus berisi rujukan, bukan key: %q", p.APIKey)
	}
	if secrets["TAGFLOW_API_KEY"] != "rahasia-123" {
		t.Errorf("key tidak tersimpan di SecretStore: %v", secrets)
	}
	if p.APIBaseURL != "https://x.test/v1/chat/completions" {
		t.Errorf("URL tidak dinormalisasi: %q", p.APIBaseURL)
	}
	if _, set := store.doc.Routes[model.ScenarioBackground]; set {
		t.Error("route kosong harus dihapus")
	}
}

func TestSaveProviderRejectedByDomainIsNotWritten(t *testing.T) {
	tests := map[string]struct {
		doc    *port.ConfigDocument
		in     port.ProviderInput
		routes map[model.Scenario]string
		want   error
	}{
		"config baru tanpa route default": {
			in:   port.ProviderInput{Name: "a", BaseURL: "https://a.test", APIKey: "k", Models: []string{"m"}},
			want: routing.ErrMissingDefaultRoute,
		},
		"provider baru tanpa API key": {
			in:     port.ProviderInput{Name: "a", BaseURL: "https://a.test", Models: []string{"m"}},
			routes: map[model.Scenario]string{model.ScenarioDefault: "a,m"},
			want:   provider.ErrInvalidProvider,
		},
		"model yang dipakai route dihapus": {
			doc:  tagflowDoc(),
			in:   port.ProviderInput{Name: "tagflow", BaseURL: "https://x.test/v1", Models: []string{"m1"}},
			want: routing.ErrRouteNotInCatalog,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			svc, store, secrets, _, _ := newConfigSvc(tc.doc)
			err := svc.SaveProvider(context.Background(), tc.in, tc.routes)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, mau %v", err, tc.want)
			}
			if store.writes != 0 || len(secrets) != 0 {
				t.Error("config/rahasia tidak boleh tersimpan bila ditolak domain")
			}
		})
	}
}

func TestSaveProviderEditKeepsOldKey(t *testing.T) {
	svc, store, secrets, _, _ := newConfigSvc(tagflowDoc())
	err := svc.SaveProvider(context.Background(),
		port.ProviderInput{Name: "TAGFLOW", BaseURL: "https://baru.test/v1", Models: []string{"m1", "m2", "m3"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(store.doc.Providers) != 1 {
		t.Fatalf("provider harus diganti, bukan ditambah: %+v", store.doc.Providers)
	}
	p := store.doc.Providers[0]
	if p.APIKey != "$TAGFLOW_API_KEY" || len(p.Models) != 3 || len(secrets) != 0 {
		t.Errorf("hasil ubah salah: %+v, secrets=%v", p, secrets)
	}
}

func TestRemoveProvider(t *testing.T) {
	doc := tagflowDoc()
	doc.Providers = append(doc.Providers, port.ProviderEntry{Name: "lain", APIBaseURL: "https://l.test", APIKey: "k", Models: []string{"x"}})
	svc, store, _, _, _ := newConfigSvc(doc)

	err := svc.RemoveProvider(context.Background(), "tagflow")
	if err == nil || !strings.Contains(err.Error(), "default, think") {
		t.Errorf("provider yang dipakai route harus ditolak, err = %v", err)
	}
	if err := svc.RemoveProvider(context.Background(), "LAIN"); err != nil {
		t.Fatal(err)
	}
	if len(store.doc.Providers) != 1 {
		t.Errorf("provider tidak terhapus: %+v", store.doc.Providers)
	}
	if err := svc.RemoveProvider(context.Background(), "tidak-ada"); err == nil {
		t.Error("provider yang tidak ada harus error")
	}
}

func TestSetRoutesValidatedByDomain(t *testing.T) {
	svc, store, _, _, _ := newConfigSvc(tagflowDoc())
	ctx := context.Background()
	if err := svc.SetRoutes(ctx, map[model.Scenario]string{model.ScenarioDefault: "tagflow,tidak-ada"}); !errors.Is(err, routing.ErrRouteNotInCatalog) {
		t.Errorf("err = %v", err)
	}
	if err := svc.SetRoutes(ctx, map[model.Scenario]string{model.ScenarioDefault: ""}); !errors.Is(err, routing.ErrMissingDefaultRoute) {
		t.Errorf("route default tidak boleh dihapus, err = %v", err)
	}
	if err := svc.SetRoutes(ctx, map[model.Scenario]string{model.ScenarioBackground: "tagflow,m2", model.ScenarioThink: ""}); err != nil {
		t.Fatal(err)
	}
	if store.doc.Routes[model.ScenarioBackground] != "tagflow,m2" || store.doc.Routes[model.ScenarioThink] != "" {
		t.Errorf("route salah: %v", store.doc.Routes)
	}
}

func TestSetServer(t *testing.T) {
	svc, store, _, _, _ := newConfigSvc(tagflowDoc())
	if err := svc.SetServer(context.Background(), 70000, ""); err == nil {
		t.Error("port tidak valid harus ditolak")
	}
	if err := svc.SetServer(context.Background(), 3999, " kunci "); err != nil {
		t.Fatal(err)
	}
	if store.doc.Port != 3999 || store.doc.APIKey != "kunci" {
		t.Errorf("server salah: %+v", store.doc)
	}

	empty, _, _, _, _ := newConfigSvc(nil)
	if err := empty.SetServer(context.Background(), 3456, ""); !errors.Is(err, ErrNoConfig) {
		t.Errorf("tanpa config harus ErrNoConfig, err = %v", err)
	}
}

func TestDiscoverModelsSortsAndExpandsKey(t *testing.T) {
	svc, _, secrets, disc, _ := newConfigSvc(nil)
	secrets["TAGFLOW_API_KEY"] = "asli"
	models, err := svc.DiscoverModels(context.Background(), "https://x.test/v1", "$TAGFLOW_API_KEY")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(models, ",") != "m-a,m-b" {
		t.Errorf("model harus terurut & unik: %v", models)
	}
	if disc.gotKey != "asli" || disc.gotURL != "https://x.test/v1/chat/completions" {
		t.Errorf("discovery dipanggil dengan %q %q", disc.gotURL, disc.gotKey)
	}
}

func TestCheck(t *testing.T) {
	svc, _, secrets, disc, llm := newConfigSvc(tagflowDoc())
	secrets["TAGFLOW_API_KEY"] = "asli"
	disc.models = []string{"M1", "lain"}

	rep, err := svc.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	pc := rep.Providers[0]
	if pc.ModelsFound != 2 || strings.Join(pc.MissingModels, ",") != "m2" {
		t.Errorf("hasil provider salah: %+v", pc)
	}
	if rep.DefaultRoute != "tagflow,m1" || rep.Reply != "Halo" || rep.ReplyErr != nil {
		t.Errorf("pesan uji salah: %+v", rep)
	}
	if llm.gotKey != "asli" || llm.gotModel != "m1" {
		t.Errorf("LLM dipanggil dengan key %q model %q", llm.gotKey, llm.gotModel)
	}

	llm.err = errors.New("401")
	disc.err = errors.New("tidak ada /models")
	rep, err = svc.Check(context.Background())
	if err != nil || rep.Providers[0].Err == nil || rep.ReplyErr == nil {
		t.Errorf("error provider harus dilaporkan, bukan menggagalkan Check: %+v %v", rep, err)
	}
}
