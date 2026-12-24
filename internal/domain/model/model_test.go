package model

import (
	"errors"
	"testing"
)

func TestParseModelRef(t *testing.T) {
	tests := []struct {
		in      string
		want    ModelRef
		wantErr bool
	}{
		{in: "openrouter,anthropic/claude-sonnet-4", want: ModelRef{"openrouter", "anthropic/claude-sonnet-4"}},
		{in: " deepseek , deepseek-chat ", want: ModelRef{"deepseek", "deepseek-chat"}},
		// dipisah di koma pertama: sisa teks tetap nama model
		{in: "p,model,dengan,koma", want: ModelRef{"p", "model,dengan,koma"}},
		{in: "tanpa-koma", wantErr: true},
		{in: ",model", wantErr: true},
		{in: "provider,", wantErr: true},
		{in: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := ParseModelRef(tt.in)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidModelRef) {
					t.Fatalf("ingin ErrInvalidModelRef, dapat %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("error tak terduga: %v", err)
			}
			if got != tt.want {
				t.Fatalf("dapat %+v, ingin %+v", got, tt.want)
			}
		})
	}
}

func TestModelRefString(t *testing.T) {
	ref := ModelRef{Provider: "ollama", Model: "qwen2.5-coder:latest"}
	if got := ref.String(); got != "ollama,qwen2.5-coder:latest" {
		t.Fatalf("dapat %q", got)
	}
	back, err := ParseModelRef(ref.String())
	if err != nil || back != ref {
		t.Fatalf("String/Parse tidak bolak-balik: %+v, %v", back, err)
	}
	if !(ModelRef{}).IsZero() || ref.IsZero() {
		t.Fatal("IsZero salah")
	}
}
