// Package model berisi shared kernel: value object kecil yang dipakai
// bersama oleh semua bounded context.
package model

import (
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidModelRef dikembalikan bila teks bukan berbentuk "provider,model".
var ErrInvalidModelRef = errors.New("model reference harus berbentuk \"provider,model\"")

// ModelRef menunjuk satu model secara utuh: pasangan provider + nama model.
type ModelRef struct {
	Provider string
	Model    string
}

// ParseModelRef membentuk ModelRef dari teks "provider,model".
// Teks dipisah di koma PERTAMA, sehingga nama model boleh mengandung koma.
func ParseModelRef(s string) (ModelRef, error) {
	provider, modelName, found := strings.Cut(s, ",")
	provider = strings.TrimSpace(provider)
	modelName = strings.TrimSpace(modelName)
	if !found || provider == "" || modelName == "" {
		return ModelRef{}, fmt.Errorf("%w: %q", ErrInvalidModelRef, s)
	}
	return ModelRef{Provider: provider, Model: modelName}, nil
}

// LooksLikeModelRef memberi tahu apakah teks ditulis dalam bentuk "provider,model".
func LooksLikeModelRef(s string) bool {
	return strings.Contains(s, ",")
}

// String mengembalikan bentuk teks "provider,model".
func (r ModelRef) String() string {
	return r.Provider + "," + r.Model
}

// IsZero bernilai true bila ModelRef belum diisi.
func (r ModelRef) IsZero() bool {
	return r.Provider == "" && r.Model == ""
}

// Scenario adalah jenis kebutuhan sebuah permintaan.
type Scenario string

const (
	ScenarioDefault     Scenario = "default"
	ScenarioBackground  Scenario = "background"
	ScenarioThink       Scenario = "think"
	ScenarioLongContext Scenario = "longContext"
	ScenarioWebSearch   Scenario = "webSearch"
	// ScenarioExplicit dan ScenarioSubagent bukan route di config; keduanya
	// hanya dipakai untuk menjelaskan asal sebuah keputusan routing.
	ScenarioExplicit Scenario = "explicit"
	ScenarioSubagent Scenario = "subagent"
)

// ConfigurableScenarios adalah scenario yang boleh diisi di bagian Router pada config.
var ConfigurableScenarios = []Scenario{
	ScenarioDefault, ScenarioBackground, ScenarioThink, ScenarioLongContext, ScenarioWebSearch,
}

// Usage adalah jumlah token yang dilaporkan provider untuk sebuah balasan.
type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

// SessionID mengenali satu sesi client. String kosong berarti tanpa sesi.
type SessionID string

// TokenCount adalah perkiraan jumlah token sebuah permintaan.
type TokenCount int
