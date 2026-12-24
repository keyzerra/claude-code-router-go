package config

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
	"github.com/keyzerra/claude-code-router-go/internal/port"
)

func TestStoreReadKeepsEnvReference(t *testing.T) {
	t.Setenv("KUNCI_STORE", "rahasia")
	path := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(path, []byte(`{"providers":[{"name":"a","api_base_url":"https://a.test","api_key":"$KUNCI_STORE","models":["m"]}],"Router":{"default":"a,m"}}`), 0o600)
	doc, err := NewJSONFileRepository(path, nil).Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if doc.Providers[0].APIKey != "$KUNCI_STORE" {
		t.Errorf("Read tidak boleh mengganti $VAR: %q", doc.Providers[0].APIKey)
	}
	if doc.Routes[model.ScenarioDefault] != "a,m" {
		t.Errorf("route salah: %v", doc.Routes)
	}
}

func TestStoreWriteRoundTripAndPreservesUnknownKeys(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "baru") // folder belum ada
	path := filepath.Join(dir, "config.json")
	repo := NewJSONFileRepository(path, nil)
	if repo.Exists() {
		t.Fatal("file belum dibuat")
	}

	os.MkdirAll(dir, 0o700)
	os.WriteFile(path, []byte(`{
	  "LOG": true,
	  "providers": [{"name":"a","api_base_url":"https://a.test","api_key":"k","models":["m"],"transformer":{"use":["x"]}}],
	  "Router": {"default":"a,m","think":"a,m","customKey":1}
	}`), 0o644)

	doc := &port.ConfigDocument{
		Host: "127.0.0.1", Port: 3999, APITimeoutMS: 1000,
		Providers: []port.ProviderEntry{
			{Name: "a", APIBaseURL: "https://a.test/v1/chat/completions", APIKey: "$A_API_KEY", Models: []string{"m", "n"}},
			{Name: "b", APIBaseURL: "https://b.test", APIKey: "kb", Models: []string{"x"}},
		},
		Routes:               map[model.Scenario]string{model.ScenarioDefault: "a,n", model.ScenarioBackground: "b,x"},
		LongContextThreshold: 1234,
	}
	if err := repo.Write(context.Background(), doc); err != nil {
		t.Fatal(err)
	}

	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("izin file = %v, mau 0600", info.Mode().Perm())
	}
	raw, _ := os.ReadFile(path)
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("hasil bukan JSON valid: %v\n%s", err, raw)
	}
	if m["LOG"] != true {
		t.Error("kunci lain (LOG) harus dipertahankan")
	}
	if _, alt := m["providers"]; alt {
		t.Error(`"providers" harus disatukan menjadi "Providers"`)
	}
	router := m["Router"].(map[string]any)
	if _, ok := router["think"]; ok {
		t.Error("route yang dihapus tidak boleh tersisa")
	}
	if router["customKey"] != float64(1) {
		t.Error("kunci Router lain harus dipertahankan")
	}
	first := m["Providers"].([]any)[0].(map[string]any)
	if first["transformer"] == nil {
		t.Error("field provider lain (transformer) harus dipertahankan")
	}
	if !strings.HasPrefix(strings.TrimSpace(string(raw)), "{\n  \"HOST\"") {
		t.Errorf("urutan kunci harus dimulai HOST:\n%s", raw)
	}

	// Hasil tulis harus terbaca lagi, sama persis.
	back, err := repo.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if back.Port != 3999 || len(back.Providers) != 2 || back.Providers[0].APIKey != "$A_API_KEY" ||
		back.Routes[model.ScenarioDefault] != "a,n" || back.LongContextThreshold != 1234 {
		t.Errorf("round trip salah: %+v", back)
	}
	// Dan bisa dipakai menjalankan server.
	t.Setenv("A_API_KEY", "isi")
	if _, err := repo.Load(context.Background()); err != nil {
		t.Errorf("config hasil tulis tidak bisa dimuat: %v", err)
	}
}

func TestStoreWriteRefusesBrokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(path, []byte(`{rusak`), 0o600)
	err := NewJSONFileRepository(path, nil).Write(context.Background(), &port.ConfigDocument{})
	if err == nil {
		t.Fatal("file rusak tidak boleh ditimpa diam-diam")
	}
	raw, _ := os.ReadFile(path)
	if string(raw) != `{rusak` {
		t.Error("isi file rusak berubah")
	}
}
