package routing

import (
	"errors"
	"testing"

	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
	"github.com/keyzerra/claude-code-router-go/internal/domain/provider"
)

// fixture: satu provider dengan beberapa model, semua route terisi.
func fixture(t *testing.T) (*provider.Catalog, Policy) {
	t.Helper()
	p, err := provider.NewProvider("mock", "http://127.0.0.1:9999", "k",
		[]string{"default", "cepat", "nalar", "panjang", "cari", "lain"}, "")
	if err != nil {
		t.Fatal(err)
	}
	cat, err := provider.NewCatalog(p)
	if err != nil {
		t.Fatal(err)
	}
	pol, err := NewPolicy(map[model.Scenario]model.ModelRef{
		model.ScenarioDefault:     {Provider: "mock", Model: "default"},
		model.ScenarioBackground:  {Provider: "mock", Model: "cepat"},
		model.ScenarioThink:       {Provider: "mock", Model: "nalar"},
		model.ScenarioLongContext: {Provider: "mock", Model: "panjang"},
		model.ScenarioWebSearch:   {Provider: "mock", Model: "cari"},
	}, 1000, cat)
	if err != nil {
		t.Fatal(err)
	}
	return cat, pol
}

func TestNewPolicyInvariants(t *testing.T) {
	cat, _ := fixture(t)
	ok := model.ModelRef{Provider: "mock", Model: "default"}

	if _, err := NewPolicy(map[model.Scenario]model.ModelRef{}, 0, cat); !errors.Is(err, ErrMissingDefaultRoute) {
		t.Errorf("ingin ErrMissingDefaultRoute, dapat %v", err)
	}
	_, err := NewPolicy(map[model.Scenario]model.ModelRef{
		model.ScenarioDefault: ok, model.ScenarioThink: {Provider: "mock", Model: "tidak-ada"},
	}, 0, cat)
	if !errors.Is(err, ErrRouteNotInCatalog) {
		t.Errorf("ingin ErrRouteNotInCatalog, dapat %v", err)
	}
	_, err = NewPolicy(map[model.Scenario]model.ModelRef{model.ScenarioDefault: ok, "image": ok}, 0, cat)
	if !errors.Is(err, ErrUnknownScenario) {
		t.Errorf("ingin ErrUnknownScenario, dapat %v", err)
	}
	pol, err := NewPolicy(map[model.Scenario]model.ModelRef{model.ScenarioDefault: ok}, 0, cat)
	if err != nil || pol.LongContextThreshold() != DefaultLongContextThreshold {
		t.Errorf("ambang default harus %d, dapat %d (%v)", DefaultLongContextThreshold, pol.LongContextThreshold(), err)
	}
}

func TestRouterScenarios(t *testing.T) {
	cat, pol := fixture(t)
	router := DefaultRouter()
	long := &model.Usage{InputTokens: 5000}
	short := &model.Usage{InputTokens: 10}

	tests := []struct {
		name         string
		profile      RequestProfile
		last         *model.Usage
		wantModel    string
		wantScenario model.Scenario
	}{
		{"default", RequestProfile{RequestedModel: "claude-sonnet-4"}, nil, "default", model.ScenarioDefault},
		{"explicit", RequestProfile{RequestedModel: "mock,lain"}, nil, "lain", model.ScenarioExplicit},
		{"explicit tidak peka huruf", RequestProfile{RequestedModel: "MOCK,Lain"}, nil, "lain", model.ScenarioExplicit},
		{"explicit tidak terdaftar -> lanjut", RequestProfile{RequestedModel: "x,y"}, nil, "default", model.ScenarioDefault},
		{"token di atas ambang", RequestProfile{RequestedModel: "claude-sonnet-4", Tokens: 1001}, nil, "panjang", model.ScenarioLongContext},
		{"token tepat di ambang", RequestProfile{RequestedModel: "claude-sonnet-4", Tokens: 1000}, nil, "default", model.ScenarioDefault},
		{"sesi panjang tapi token < 20000", RequestProfile{RequestedModel: "claude-sonnet-4", Tokens: 900}, long, "default", model.ScenarioDefault},
		{"subagent", RequestProfile{RequestedModel: "claude-sonnet-4", SubagentModel: "mock,lain"}, nil, "lain", model.ScenarioSubagent},
		{"subagent tidak terdaftar -> lanjut", RequestProfile{RequestedModel: "claude-sonnet-4", SubagentModel: "x,y"}, nil, "default", model.ScenarioDefault},
		{"haiku 3.5", RequestProfile{RequestedModel: "claude-3-5-haiku-20241022"}, nil, "cepat", model.ScenarioBackground},
		{"haiku 4.5", RequestProfile{RequestedModel: "claude-haiku-4-5"}, nil, "cepat", model.ScenarioBackground},
		{"thinking", RequestProfile{RequestedModel: "claude-sonnet-4", HasThinking: true}, nil, "nalar", model.ScenarioThink},
		{"web search", RequestProfile{RequestedModel: "claude-sonnet-4", HasWebSearchTool: true}, nil, "cari", model.ScenarioWebSearch},
		{"usage sesi pendek tidak berpengaruh", RequestProfile{RequestedModel: "claude-sonnet-4", Tokens: 30000}, short, "panjang", model.ScenarioLongContext},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := router.Route(Input{Profile: tt.profile, LastUsage: tt.last, Policy: pol, Catalog: cat})
			if d.Ref.Model != tt.wantModel || d.Scenario != tt.wantScenario {
				t.Fatalf("dapat %s/%s, ingin %s/%s (alasan: %s)", d.Ref, d.Scenario, tt.wantModel, tt.wantScenario, d.Reason)
			}
		})
	}
}

// Konteks panjang juga terpicu bila sesi sebelumnya panjang DAN token sekarang > 20.000.
func TestLongContextFromSession(t *testing.T) {
	cat, _ := fixture(t)
	pol, err := NewPolicy(map[model.Scenario]model.ModelRef{
		model.ScenarioDefault:     {Provider: "mock", Model: "default"},
		model.ScenarioLongContext: {Provider: "mock", Model: "panjang"},
	}, 60_000, cat)
	if err != nil {
		t.Fatal(err)
	}
	last := &model.Usage{InputTokens: 70_000}
	in := Input{Profile: RequestProfile{Tokens: 25_000}, LastUsage: last, Policy: pol, Catalog: cat}
	if d := DefaultRouter().Route(in); d.Scenario != model.ScenarioLongContext {
		t.Fatalf("sesi panjang + 25.000 token harus longContext, dapat %s", d.Scenario)
	}
	in.Profile.Tokens = 15_000
	if d := DefaultRouter().Route(in); d.Scenario != model.ScenarioDefault {
		t.Fatalf("sesi panjang + 15.000 token harus default, dapat %s", d.Scenario)
	}
}

// Bila beberapa aturan cocok, yang berprioritas lebih tinggi menang.
func TestRulePriority(t *testing.T) {
	cat, pol := fixture(t)
	everything := RequestProfile{
		RequestedModel: "claude-haiku-4-5", Tokens: 5000, HasThinking: true,
		HasWebSearchTool: true, SubagentModel: "mock,lain",
	}
	d := DefaultRouter().Route(Input{Profile: everything, Policy: pol, Catalog: cat})
	if d.Scenario != model.ScenarioLongContext {
		t.Fatalf("longContext (prioritas 2) harus menang, dapat %s", d.Scenario)
	}
	everything.Tokens = 10
	d = DefaultRouter().Route(Input{Profile: everything, Policy: pol, Catalog: cat})
	if d.Scenario != model.ScenarioSubagent {
		t.Fatalf("subagent (prioritas 3) harus menang, dapat %s", d.Scenario)
	}
}

// Rule scenario dilewati bila route-nya tidak dikonfigurasi.
func TestScenarioWithoutRouteFallsThrough(t *testing.T) {
	cat, _ := fixture(t)
	pol, _ := NewPolicy(map[model.Scenario]model.ModelRef{
		model.ScenarioDefault: {Provider: "mock", Model: "default"},
		model.ScenarioThink:   {Provider: "mock", Model: "nalar"},
	}, 0, cat)
	// haiku cocok dengan BackgroundRule, tapi route background kosong -> lanjut ke ThinkRule
	in := Input{Profile: RequestProfile{RequestedModel: "claude-haiku-4-5", HasThinking: true}, Policy: pol, Catalog: cat}
	if d := DefaultRouter().Route(in); d.Scenario != model.ScenarioThink {
		t.Fatalf("ingin think, dapat %s", d.Scenario)
	}
}

// Router bisa disusun ulang tanpa mengubah kode rule (pola Strategy).
func TestCustomRuleOrder(t *testing.T) {
	cat, pol := fixture(t)
	router := NewRouter(ThinkRule{}, BackgroundRule{})
	in := Input{Profile: RequestProfile{RequestedModel: "claude-haiku-4-5", HasThinking: true}, Policy: pol, Catalog: cat}
	if d := router.Route(in); d.Scenario != model.ScenarioThink {
		t.Fatalf("urutan kustom tidak dihormati, dapat %s", d.Scenario)
	}
}
