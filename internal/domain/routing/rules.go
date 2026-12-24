package routing

import (
	"fmt"
	"strings"

	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
)

// longContextSessionFloor: bila sesi sebelumnya sudah berkonteks panjang,
// permintaan sekarang ikut dianggap panjang asalkan di atas angka ini.
const longContextSessionFloor model.TokenCount = 20_000

// scenarioDecision membuat keputusan untuk scenario yang dikonfigurasi.
// ok=false bila route scenario tersebut tidak diisi di config.
func scenarioDecision(p Policy, s model.Scenario, reason string) (Decision, bool) {
	ref, ok := p.Route(s)
	if !ok {
		return Decision{}, false
	}
	return Decision{Ref: ref, Scenario: s, Reason: reason}, true
}

// canonicalRef mengurai teks "provider,model" dan memastikan terdaftar di
// katalog; hasilnya memakai penulisan resmi dari config.
func canonicalRef(in Input, s string) (model.ModelRef, bool) {
	ref, err := model.ParseModelRef(s)
	if err != nil {
		return model.ModelRef{}, false
	}
	return in.Catalog.Canonical(ref)
}

// ExplicitModelRule (prioritas 1): client menulis "provider,model" yang terdaftar.
type ExplicitModelRule struct{}

func (ExplicitModelRule) Name() string { return "explicit-model" }

func (ExplicitModelRule) Evaluate(in Input) (Decision, bool) {
	if !model.LooksLikeModelRef(in.Profile.RequestedModel) {
		return Decision{}, false
	}
	ref, ok := canonicalRef(in, in.Profile.RequestedModel)
	if !ok {
		return Decision{}, false
	}
	return Decision{Ref: ref, Scenario: model.ScenarioExplicit, Reason: "model ditulis langsung oleh client"}, true
}

// LongContextRule (prioritas 2): permintaan berkonteks panjang.
type LongContextRule struct{}

func (LongContextRule) Name() string { return "long-context" }

func (LongContextRule) Evaluate(in Input) (Decision, bool) {
	threshold := in.Policy.LongContextThreshold()
	tokens := in.Profile.Tokens
	overThreshold := tokens > threshold
	sessionWasLong := in.LastUsage != nil &&
		model.TokenCount(in.LastUsage.InputTokens) > threshold &&
		tokens > longContextSessionFloor
	if !overThreshold && !sessionWasLong {
		return Decision{}, false
	}
	return scenarioDecision(in.Policy, model.ScenarioLongContext,
		fmt.Sprintf("token %d melebihi ambang %d", tokens, threshold))
}

// SubagentRule (prioritas 3): model ditentukan lewat tag <CCR-SUBAGENT-MODEL>.
type SubagentRule struct{}

func (SubagentRule) Name() string { return "subagent" }

func (SubagentRule) Evaluate(in Input) (Decision, bool) {
	if in.Profile.SubagentModel == "" {
		return Decision{}, false
	}
	ref, ok := canonicalRef(in, in.Profile.SubagentModel)
	if !ok {
		return Decision{}, false
	}
	return Decision{Ref: ref, Scenario: model.ScenarioSubagent, Reason: "ditentukan oleh tag subagent"}, true
}

// BackgroundRule (prioritas 4): model kelas haiku dianggap tugas latar belakang.
type BackgroundRule struct{}

func (BackgroundRule) Name() string { return "background" }

func (BackgroundRule) Evaluate(in Input) (Decision, bool) {
	if !strings.Contains(strings.ToLower(in.Profile.RequestedModel), "haiku") {
		return Decision{}, false
	}
	return scenarioDecision(in.Policy, model.ScenarioBackground,
		"model "+in.Profile.RequestedModel+" adalah tugas latar belakang")
}

// ThinkRule (prioritas 5): client meminta mode penalaran.
type ThinkRule struct{}

func (ThinkRule) Name() string { return "think" }

func (ThinkRule) Evaluate(in Input) (Decision, bool) {
	if !in.Profile.HasThinking {
		return Decision{}, false
	}
	return scenarioDecision(in.Policy, model.ScenarioThink, "client meminta mode thinking")
}

// WebSearchRule (prioritas 6): permintaan membawa tool pencarian web.
type WebSearchRule struct{}

func (WebSearchRule) Name() string { return "web-search" }

func (WebSearchRule) Evaluate(in Input) (Decision, bool) {
	if !in.Profile.HasWebSearchTool {
		return Decision{}, false
	}
	return scenarioDecision(in.Policy, model.ScenarioWebSearch, "permintaan memakai tool web search")
}
