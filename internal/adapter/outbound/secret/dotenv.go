// Package secret menyediakan adapter SecretStore berbasis file .env.
//
// API key provider disimpan di ~/.claude-code-router/.env (izin 0600),
// sedangkan config.json hanya berisi rujukan "$NAMA_VARIABEL". Dengan begitu
// config aman dibagikan, dan pengguna tidak perlu `export` setiap kali.
package secret

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// DotEnvFile adalah SecretStore yang menyimpan rahasia di file .env.
type DotEnvFile struct {
	path string
}

var _ port.SecretStore = (*DotEnvFile)(nil)

// DefaultPath mengembalikan lokasi file .env di sebelah config.
func DefaultPath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), ".env")
}

// NewDotEnvFile membuat SecretStore untuk file di path tertentu.
func NewDotEnvFile(path string) *DotEnvFile { return &DotEnvFile{path: path} }

// Path mengembalikan lokasi file .env.
func (f *DotEnvFile) Path() string { return f.path }

// Set menyimpan atau mengganti satu rahasia.
func (f *DotEnvFile) Set(name, value string) error {
	if strings.ContainsAny(value, "\r\n") {
		return fmt.Errorf("nilai %s tidak boleh berisi baris baru", name)
	}
	lines, _ := f.lines()
	entry := name + "=" + value
	replaced := false
	for i, line := range lines {
		if k, _, ok := parseLine(line); ok && k == name {
			lines[i], replaced = entry, true
		}
	}
	if !replaced {
		if len(lines) == 0 {
			lines = append(lines, "# Dibuat oleh ccr-go. Berisi API key provider; jangan dibagikan.")
		}
		lines = append(lines, entry)
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(f.path), ".env-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(strings.Join(lines, "\n") + "\n"); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), f.path)
}

// Values membaca semua rahasia di file.
func (f *DotEnvFile) Values() map[string]string {
	out := map[string]string{}
	lines, _ := f.lines()
	for _, line := range lines {
		if k, v, ok := parseLine(line); ok {
			out[k] = v
		}
	}
	return out
}

// lookup mencari nilai: environment variable lebih diutamakan daripada
// file .env, sama seperti urutan saat server dijalankan.
func (f *DotEnvFile) lookup(name string, file map[string]string) (string, bool) {
	if v, ok := os.LookupEnv(name); ok {
		return v, true
	}
	v, ok := file[name]
	return v, ok
}

var envPattern = regexp.MustCompile(`\$\{([^}]+)\}|\$([A-Z_][A-Z0-9_]*)`)

// Expand mengganti $VAR / ${VAR}. Variabel yang tidak ditemukan dibiarkan.
func (f *DotEnvFile) Expand(s string) string {
	if !strings.Contains(s, "$") {
		return s
	}
	file := f.Values()
	return envPattern.ReplaceAllStringFunc(s, func(match string) string {
		sub := envPattern.FindStringSubmatch(match)
		name := sub[1]
		if name == "" {
			name = sub[2]
		}
		if v, ok := f.lookup(name, file); ok {
			return v
		}
		return match
	})
}

// LoadIntoEnv memasukkan isi .env ke environment proses, kecuali variabel
// yang sudah diisi pengguna (nilai dari terminal lebih diutamakan).
// Dipanggil sebelum config dimuat agar "$NAMA_VARIABEL" di config terisi.
func (f *DotEnvFile) LoadIntoEnv() error {
	for k, v := range f.Values() {
		if _, set := os.LookupEnv(k); !set {
			if err := os.Setenv(k, v); err != nil {
				return err
			}
		}
	}
	return nil
}

func (f *DotEnvFile) lines() ([]string, error) {
	data, err := os.ReadFile(f.path)
	if err != nil {
		return nil, err
	}
	var lines []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	return lines, sc.Err()
}

// parseLine membaca baris "NAMA=nilai" (boleh diawali "export ", nilai
// boleh diapit tanda kutip). Komentar dan baris kosong diabaikan.
func parseLine(line string) (string, string, bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	line = strings.TrimPrefix(line, "export ")
	k, v, ok := strings.Cut(line, "=")
	if !ok {
		return "", "", false
	}
	k, v = strings.TrimSpace(k), strings.TrimSpace(v)
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		v = v[1 : len(v)-1]
	}
	return k, v, k != ""
}
