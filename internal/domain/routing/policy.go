// Package routing adalah core domain: memilih model untuk setiap permintaan.
package routing

import (
	"errors"
	"fmt"

	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
	"github.com/keyzerra/claude-code-router-go/internal/domain/provider"
)

// DefaultLongContextThreshold adalah ambang konteks panjang bila tidak diatur.
const DefaultLongContextThreshold model.TokenCount = 60_000

// Error domain routing.
var (
	ErrMissingDefaultRoute = errors.New("route default wajib diisi")
	ErrUnknownScenario     = errors.New("scenario tidak dikenal")
	ErrRouteNotInCatalog   = errors.New("route menunjuk model yang tidak terdaftar")
)

// Policy adalah aggregate berisi route per scenario dan ambang konteks panjang.
type Policy struct {
	routes    map[model.Scenario]model.ModelRef
	threshold model.TokenCount
}

// NewPolicy membuat Policy dan memeriksa invariant:
//   - route default wajib ada;
//   - hanya scenario yang dikenal;
//   - setiap route harus menunjuk model yang terdaftar di katalog.
func NewPolicy(routes map[model.Scenario]model.ModelRef, threshold model.TokenCount, catalog *provider.Catalog) (Policy, error) {
	if _, ok := routes[model.ScenarioDefault]; !ok {
		return Policy{}, ErrMissingDefaultRoute
	}
	cleaned := make(map[model.Scenario]model.ModelRef, len(routes))
	for scenario, ref := range routes {
		if !isConfigurable(scenario) {
			return Policy{}, fmt.Errorf("%w: %s", ErrUnknownScenario, scenario)
		}
		if !catalog.Contains(ref) {
			return Policy{}, fmt.Errorf("%w: %s -> %s", ErrRouteNotInCatalog, scenario, ref)
		}
		cleaned[scenario] = ref
	}
	if threshold <= 0 {
		threshold = DefaultLongContextThreshold
	}
	return Policy{routes: cleaned, threshold: threshold}, nil
}

// Route mengembalikan model untuk sebuah scenario, bila dikonfigurasi.
func (p Policy) Route(s model.Scenario) (model.ModelRef, bool) {
	ref, ok := p.routes[s]
	return ref, ok
}

// Default mengembalikan route default (selalu ada).
func (p Policy) Default() model.ModelRef {
	return p.routes[model.ScenarioDefault]
}

// LongContextThreshold mengembalikan ambang konteks panjang.
func (p Policy) LongContextThreshold() model.TokenCount {
	return p.threshold
}

func isConfigurable(s model.Scenario) bool {
	for _, c := range model.ConfigurableScenarios {
		if c == s {
			return true
		}
	}
	return false
}
