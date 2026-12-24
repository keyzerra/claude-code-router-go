package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	httpadapter "github.com/keyzerra/claude-code-router-go/internal/adapter/inbound/http"
	"github.com/keyzerra/claude-code-router-go/internal/adapter/outbound/config"
	"github.com/keyzerra/claude-code-router-go/internal/adapter/outbound/llm"
	"github.com/keyzerra/claude-code-router-go/internal/adapter/outbound/llm/openai"
	"github.com/keyzerra/claude-code-router-go/internal/adapter/outbound/secret"
	"github.com/keyzerra/claude-code-router-go/internal/adapter/outbound/session"
	"github.com/keyzerra/claude-code-router-go/internal/adapter/outbound/tokenizer"
	"github.com/keyzerra/claude-code-router-go/internal/application"
	"github.com/keyzerra/claude-code-router-go/internal/domain/provider"
	"github.com/keyzerra/claude-code-router-go/internal/domain/routing"
	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// loadServerConfig memuat .env (API key) lalu config.
func loadServerConfig(ctx context.Context, configPath string, log *slog.Logger) (*port.Config, error) {
	if err := secret.NewDotEnvFile(secret.DefaultPath(configPath)).LoadIntoEnv(); err != nil {
		return nil, err
	}
	return config.NewJSONFileRepository(configPath, log).Load(ctx)
}

// runServer menjalankan HTTP server sampai dihentikan (Ctrl+C / SIGTERM).
func runServer(configPath string, debug bool) error {
	level := slog.LevelInfo
	if debug {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Adapter keluar: config (+ API key dari .env).
	cfg, err := loadServerConfig(ctx, configPath, log)
	if err != nil {
		return err
	}

	// Adapter keluar: tokenizer (cadangan: estimasi bila tiktoken gagal).
	var tokens port.TokenCounter = tokenizer.EstimateCounter{}
	if tk, err := tokenizer.NewTiktokenCounter(); err == nil {
		tokens = tk
	} else {
		log.Warn("tiktoken tidak tersedia, memakai estimasi token", "error", err)
	}

	// Adapter keluar: klien LLM per format.
	llmClient := llm.NewRegistry().
		Register(provider.FormatOpenAI, openai.NewClient(&http.Client{Timeout: cfg.Server.APITimeout}))

	// Application (use case) dengan domain Router.
	svc := application.NewMessageService(cfg, routing.DefaultRouter(), llmClient,
		session.NewMemoryLRU(session.DefaultCapacity), tokens, log)

	// Adapter masuk: HTTP.
	srv := httpadapter.NewServer(cfg.Server, svc, log)

	// Port dibuka lebih dulu: bila sudah dipakai, berhenti sebelum
	// menyentuh file PID milik server lain.
	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return err
	}
	pidFile := pidPath(configPath)
	if err := writePID(pidFile); err != nil {
		log.Warn("tidak bisa menulis file PID", "error", err)
	}
	defer removePID(pidFile)

	errCh := make(chan error, 1)
	go func() {
		log.Info("ccr-go berjalan", "addr", "http://"+srv.Addr, "providers", len(cfg.Catalog.Providers()), "config", configPath)
		errCh <- srv.Serve(ln)
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("mematikan server...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
	return nil
}
