package secret

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetCreatesAndReplaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", ".env")
	f := NewDotEnvFile(path)
	if err := f.Set("A_API_KEY", "satu"); err != nil {
		t.Fatal(err)
	}
	if err := f.Set("B_API_KEY", "dua"); err != nil {
		t.Fatal(err)
	}
	if err := f.Set("A_API_KEY", "tiga"); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("izin = %v, mau 0600", info.Mode().Perm())
	}
	raw, _ := os.ReadFile(path)
	if strings.Count(string(raw), "A_API_KEY=") != 1 {
		t.Errorf("A_API_KEY harus diganti, bukan ditambah:\n%s", raw)
	}
	v := f.Values()
	if v["A_API_KEY"] != "tiga" || v["B_API_KEY"] != "dua" {
		t.Errorf("isi salah: %v", v)
	}
	if err := f.Set("X", "a\nb"); err == nil {
		t.Error("nilai dengan baris baru harus ditolak")
	}
}

func TestParseFormats(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	os.WriteFile(path, []byte("# komentar\n\nexport A=1\nB=\"dua dua\"\nC='tiga'\nrusak\n"), 0o600)
	v := NewDotEnvFile(path).Values()
	if v["A"] != "1" || v["B"] != "dua dua" || v["C"] != "tiga" || len(v) != 3 {
		t.Errorf("hasil parse salah: %v", v)
	}
}

func TestExpandAndLoadIntoEnvPreferTerminal(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	f := NewDotEnvFile(path)
	f.Set("CCR_UJI_FILE", "dari-file")
	f.Set("CCR_UJI_DUA", "file-dua")
	t.Setenv("CCR_UJI_DUA", "dari-terminal")

	if got := f.Expand("$CCR_UJI_FILE"); got != "dari-file" {
		t.Errorf("Expand = %q", got)
	}
	if got := f.Expand("${CCR_UJI_DUA}"); got != "dari-terminal" {
		t.Errorf("environment harus lebih diutamakan, Expand = %q", got)
	}
	if got := f.Expand("$CCR_TIDAK_ADA"); got != "$CCR_TIDAK_ADA" {
		t.Errorf("variabel tak dikenal harus dibiarkan, Expand = %q", got)
	}

	os.Unsetenv("CCR_UJI_FILE")
	t.Cleanup(func() { os.Unsetenv("CCR_UJI_FILE") })
	if err := f.LoadIntoEnv(); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("CCR_UJI_FILE") != "dari-file" || os.Getenv("CCR_UJI_DUA") != "dari-terminal" {
		t.Errorf("LoadIntoEnv salah: %q %q", os.Getenv("CCR_UJI_FILE"), os.Getenv("CCR_UJI_DUA"))
	}
}

func TestMissingFileIsEmpty(t *testing.T) {
	f := NewDotEnvFile(filepath.Join(t.TempDir(), "tidak-ada"))
	if len(f.Values()) != 0 || f.LoadIntoEnv() != nil {
		t.Error("file yang belum ada harus dianggap kosong")
	}
}
