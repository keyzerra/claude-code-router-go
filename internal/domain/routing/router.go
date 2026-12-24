package routing

import (
	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
	"github.com/keyzerra/claude-code-router-go/internal/domain/provider"
)

// RequestProfile adalah ringkasan fakta tentang sebuah permintaan,
// cukup untuk mengambil keputusan routing tanpa melihat isi pesannya.
type RequestProfile struct {
	RequestedModel   string           // nilai field model dari client
	Tokens           model.TokenCount // perkiraan token permintaan ini
	HasThinking      bool             // client meminta mode penalaran
	HasWebSearchTool bool             // ada tool pencarian web
	SubagentModel    string           // isi tag <CCR-SUBAGENT-MODEL>, bila ada
}

// Decision adalah hasil routing.
type Decision struct {
	Ref      model.ModelRef
	Scenario model.Scenario
	Reason   string
}

// Input adalah semua yang dibutuhkan sebuah Rule untuk menilai.
type Input struct {
	Profile   RequestProfile
	LastUsage *model.Usage // usage permintaan sebelumnya di sesi yang sama (boleh nil)
	Policy    Policy
	Catalog   *provider.Catalog
}

// Rule adalah satu aturan routing (pola Strategy / Chain of Responsibility).
// Evaluate mengembalikan ok=false bila aturan tidak berlaku.
type Rule interface {
	Name() string
	Evaluate(in Input) (d Decision, ok bool)
}

// Router menjalankan daftar Rule secara berurutan.
type Router struct {
	rules []Rule
}

// NewRouter membuat Router dengan urutan aturan yang diberikan.
func NewRouter(rules ...Rule) Router {
	return Router{rules: rules}
}

// DefaultRouter membuat Router dengan urutan aturan yang sama seperti
// Claude Code Router asli.
func DefaultRouter() Router {
	return NewRouter(
		ExplicitModelRule{},
		LongContextRule{},
		SubagentRule{},
		BackgroundRule{},
		ThinkRule{},
		WebSearchRule{},
	)
}

// Route mengembalikan keputusan dari aturan pertama yang cocok.
// Bila tidak ada yang cocok, dipakai route default.
func (r Router) Route(in Input) Decision {
	for _, rule := range r.rules {
		if d, ok := rule.Evaluate(in); ok {
			return d
		}
	}
	return Decision{
		Ref:      in.Policy.Default(),
		Scenario: model.ScenarioDefault,
		Reason:   "tidak ada aturan khusus yang cocok",
	}
}
