package openai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNormalizeBaseURL(t *testing.T) {
	d := NewDiscovery(nil)
	for in, want := range map[string]string{
		"https://api.tagflow-ai.com/v1":                  "https://api.tagflow-ai.com/v1/chat/completions",
		" https://api.tagflow-ai.com/v1/ ":               "https://api.tagflow-ai.com/v1/chat/completions",
		"https://openrouter.ai/api/v1/chat/completions":  "https://openrouter.ai/api/v1/chat/completions",
		"https://openrouter.ai/api/v1/chat/completions/": "https://openrouter.ai/api/v1/chat/completions",
		"http://localhost:11434/v1":                      "http://localhost:11434/v1/chat/completions",
		"":                                               "",
	} {
		if got := d.NormalizeBaseURL(in); got != want {
			t.Errorf("NormalizeBaseURL(%q) = %q, mau %q", in, got, want)
		}
	}
}

func TestListModels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer kunci" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":"invalid key"}`))
			return
		}
		w.Write([]byte(`{"object":"list","data":[{"id":"model-a"},{"id":""},{"id":"model-b"}]}`))
	}))
	defer srv.Close()
	d := NewDiscovery(srv.Client())
	ctx := context.Background()

	models, err := d.ListModels(ctx, srv.URL+"/v1/chat/completions", "kunci")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(models, ",") != "model-a,model-b" {
		t.Errorf("models = %v", models)
	}
	// URL tanpa /chat/completions juga diterima.
	if _, err := d.ListModels(ctx, srv.URL+"/v1", "kunci"); err != nil {
		t.Errorf("URL pendek: %v", err)
	}
	if _, err := d.ListModels(ctx, srv.URL+"/v1", "salah"); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("key salah harus melaporkan status 401, err = %v", err)
	}
	if _, err := d.ListModels(ctx, srv.URL+"/lain", "kunci"); err == nil {
		t.Error("endpoint tanpa /models harus error")
	}
	if _, err := d.ListModels(ctx, "http://127.0.0.1:1", "kunci"); err == nil {
		t.Error("server mati harus error")
	}
}
