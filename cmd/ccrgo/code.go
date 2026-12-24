package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
)

// runCode menjalankan Claude Code yang diarahkan ke ccr-go. Bila server
// belum berjalan, server dinyalakan di latar belakang lebih dulu.
func runCode(configPath string, claudeArgs []string) error {
	cfg, err := loadServerConfig(context.Background(), configPath, quietLogger())
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("config belum ada di %s; jalankan `ccrgo init` terlebih dahulu", configPath)
	}
	if err != nil {
		return err
	}
	claude, err := exec.LookPath("claude")
	if err != nil {
		return errors.New("Claude Code belum terpasang; pasang dengan: npm install -g @anthropic-ai/claude-code")
	}

	addr := clientAddr(cfg.Server)
	if !serverUp(addr) {
		if err := startBackground(configPath, addr); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "✓ Server ccr-go jalan di %s (hentikan: ccrgo stop)\n", addr)
	}

	// Claude Code selalu butuh token; bila APIKEY kosong, server tidak
	// memeriksanya, jadi nilai apa pun boleh.
	token := cfg.Server.APIKey
	if token == "" {
		token = "ccr-go"
	}
	cmd := exec.Command(claude, claudeArgs...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = append(withoutEnv(os.Environ(), "ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN", "API_TIMEOUT_MS"),
		"ANTHROPIC_BASE_URL="+addr,
		"ANTHROPIC_AUTH_TOKEN="+token,
		"API_TIMEOUT_MS="+strconv.FormatInt(cfg.Server.APITimeout.Milliseconds(), 10),
	)

	// Ctrl+C ditangani Claude Code sendiri; ccr cukup menunggu.
	signal.Ignore(os.Interrupt)
	defer signal.Reset(os.Interrupt)
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.ExitCode())
		}
		return err
	}
	return nil
}

// withoutEnv membuang variabel tertentu dari daftar environment.
func withoutEnv(env []string, names ...string) []string {
	out := env[:0:0]
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		drop := false
		for _, n := range names {
			if name == n {
				drop = true
			}
		}
		if !drop {
			out = append(out, kv)
		}
	}
	return out
}
