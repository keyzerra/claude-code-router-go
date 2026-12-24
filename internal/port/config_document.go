package port

import (
	"fmt"
	"strings"

	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
	"github.com/keyzerra/claude-code-router-go/internal/domain/provider"
	"github.com/keyzerra/claude-code-router-go/internal/domain/routing"
)

// ConfigDocument adalah isi file config dalam bentuk yang bisa diedit lalu
// disimpan kembali. Berbeda dengan Config, nilai seperti "$TAGFLOW_API_KEY"
// TIDAK diganti dengan isi environment variable-nya, agar rahasia tidak
// ikut tertulis ke file saat config disimpan.
type ConfigDocument struct {
	Host                 string
	Port                 int
	APIKey               string
	APITimeoutMS         int
	Providers            []ProviderEntry
	Routes               map[model.Scenario]string // contoh: default -> "tagflow,tagflow-code-27b"
	LongContextThreshold int
}

// ProviderEntry adalah satu provider di ConfigDocument.
type ProviderEntry struct {
	Name       string
	APIBaseURL string
	APIKey     string // biasanya rujukan "$NAMA_VARIABEL"
	Models     []string
	Format     string
}

// Provider mencari provider berdasarkan nama (tidak peka huruf besar/kecil).
func (d *ConfigDocument) Provider(name string) (ProviderEntry, int, bool) {
	for i, p := range d.Providers {
		if strings.EqualFold(p.Name, name) {
			return p, i, true
		}
	}
	return ProviderEntry{}, -1, false
}

// Build mengubah dokumen menjadi objek domain. Semua aturan bisnis
// (provider valid, nama unik, route wajib menunjuk model yang
// terdaftar, route default wajib ada) diperiksa oleh domain, bukan di sini.
func (d *ConfigDocument) Build() (*provider.Catalog, routing.Policy, error) {
	providers := make([]provider.Provider, 0, len(d.Providers))
	for _, p := range d.Providers {
		prov, err := provider.NewProvider(p.Name, p.APIBaseURL, p.APIKey, p.Models, provider.Format(p.Format))
		if err != nil {
			return nil, routing.Policy{}, err
		}
		providers = append(providers, prov)
	}
	catalog, err := provider.NewCatalog(providers...)
	if err != nil {
		return nil, routing.Policy{}, err
	}
	routes := map[model.Scenario]model.ModelRef{}
	for scenario, value := range d.Routes {
		if value == "" {
			continue
		}
		ref, err := model.ParseModelRef(value)
		if err != nil {
			return nil, routing.Policy{}, fmt.Errorf("Router.%s: %w", scenario, err)
		}
		routes[scenario] = ref
	}
	policy, err := routing.NewPolicy(routes, model.TokenCount(d.LongContextThreshold), catalog)
	if err != nil {
		return nil, routing.Policy{}, err
	}
	return catalog, policy, nil
}

// Clone membuat salinan dalam, agar perubahan dicoba tanpa merusak aslinya.
func (d *ConfigDocument) Clone() *ConfigDocument {
	c := *d
	c.Providers = make([]ProviderEntry, len(d.Providers))
	for i, p := range d.Providers {
		p.Models = append([]string(nil), p.Models...)
		c.Providers[i] = p
	}
	c.Routes = make(map[model.Scenario]string, len(d.Routes))
	for k, v := range d.Routes {
		c.Routes[k] = v
	}
	return &c
}
