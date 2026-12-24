package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/keyzerra/claude-code-router-go/internal/port"
)

func TestSplitConfigFlag(t *testing.T) {
	path, rest := splitConfigFlag([]string{"-p", "halo", "-config", "a.json", "--model", "x,y"})
	if filepath.Base(path) != "a.json" || !filepath.IsAbs(path) {
		t.Errorf("path = %q", path)
	}
	if strings.Join(rest, " ") != "-p halo --model x,y" {
		t.Errorf("argumen untuk claude = %q", rest)
	}
	path, rest = splitConfigFlag([]string{"--config=b.json"})
	if filepath.Base(path) != "b.json" || len(rest) != 0 {
		t.Errorf("bentuk --config= salah: %q %q", path, rest)
	}
}

func TestWithoutEnv(t *testing.T) {
	got := withoutEnv([]string{"A=1", "ANTHROPIC_API_KEY=x", "B=2=3", "ANTHROPIC_BASE_URL=y"}, "ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL")
	if strings.Join(got, ";") != "A=1;B=2=3" {
		t.Errorf("withoutEnv = %v", got)
	}
}

func TestClientAddr(t *testing.T) {
	for host, want := range map[string]string{
		"":          "http://127.0.0.1:3456",
		"0.0.0.0":   "http://127.0.0.1:3456",
		"127.0.0.1": "http://127.0.0.1:3456",
		"::1":       "http://[::1]:3456",
	} {
		if got := clientAddr(port.ServerSettings{Host: host, Port: 3456, APITimeout: time.Second}); got != want {
			t.Errorf("clientAddr(%q) = %q, mau %q", host, got, want)
		}
	}
}

func TestPIDFileOnlyRemovedByOwner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ccrgo.pid")
	os.WriteFile(path, []byte("999999"), 0o600)
	removePID(path)
	if _, err := os.Stat(path); err != nil {
		t.Error("file PID milik proses lain tidak boleh dihapus")
	}
	if err := writePID(path); err != nil {
		t.Fatal(err)
	}
	if pid, _ := readPID(path); pid != os.Getpid() {
		t.Errorf("pid = %d", pid)
	}
	removePID(path)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("file PID milik sendiri harus terhapus")
	}
}

func TestVersion(t *testing.T) {
	old := version
	defer func() { version = old }()
	version = "v1.2.3"
	if got := currentVersion(); got != "v1.2.3" {
		t.Errorf("versi dari ldflags = %q", got)
	}
	version = ""
	if got := currentVersion(); got == "" {
		t.Error("tanpa ldflags harus tetap ada versi (minimal dev)")
	}
}
