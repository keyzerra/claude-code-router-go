// Command ccrgo menjalankan ccr-go: rewrite Claude Code Router dengan Go
// dan arsitektur hexagonal.
//
// Paket ini adalah composition root: satu-satunya tempat semua adapter
// dibuat dan dirangkai dengan application. Ada dua inbound adapter:
// HTTP server (untuk Claude Code) dan CLI interaktif (untuk pengguna).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/keyzerra/claude-code-router-go/internal/adapter/inbound/cli"
	"github.com/keyzerra/claude-code-router-go/internal/adapter/outbound/config"
	"github.com/keyzerra/claude-code-router-go/internal/adapter/outbound/llm"
	"github.com/keyzerra/claude-code-router-go/internal/adapter/outbound/llm/openai"
	"github.com/keyzerra/claude-code-router-go/internal/adapter/outbound/secret"
	"github.com/keyzerra/claude-code-router-go/internal/application"
	"github.com/keyzerra/claude-code-router-go/internal/domain/provider"
)

const usage = `Claude Code Router-go: router untuk Claude Code

  ccrgo                       menu interaktif
  ccrgo init                  setup pertama
  ccrgo code [argumen]        jalankan Claude Code (server menyala otomatis)
  ccrgo check                 cek koneksi provider
  ccrgo show                  lihat config
  ccrgo provider add|edit|remove|list
  ccrgo route                 atur model per route
  ccrgo server                atur port dan kunci akses
  ccrgo start|status|stop     kelola server
  ccrgo version               tampilkan versi

Opsi: -config PATH (bawaan ~/.claude-code-router/config.json)
`

func main() {
	err := run(os.Args[1:])
	switch {
	case err == nil:
	case errors.Is(err, cli.ErrCancelled):
		fmt.Fprintln(os.Stderr, err)
	default:
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	// Kompatibel dengan cara lama: `ccrgo -config x.json [-debug]` = jalankan server.
	if len(args) > 0 && strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "-h", "-help", "--help":
			fmt.Print(usage)
			return nil
		case "-v", "-version", "--version":
			fmt.Println("ccrgo", currentVersion())
			return nil
		}
		return cmdStart(args)
	}
	if len(args) == 0 {
		return cmdMenu(nil)
	}

	cmd, rest := args[0], args[1:]
	switch cmd {
	case "start":
		return cmdStart(rest)
	case "code":
		path, claudeArgs := splitConfigFlag(rest)
		return runCode(path, claudeArgs)
	case "status":
		return withConfig(cmd, rest, cmdStatus)
	case "stop":
		return withConfig(cmd, rest, cmdStop)
	case "menu":
		return cmdMenu(rest)
	case "init", "show", "check", "route", "server":
		return withConfig(cmd, rest, func(path string) error {
			app := newCLI(path)
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			switch cmd {
			case "init":
				return app.Init(ctx)
			case "show":
				return app.Show(ctx)
			case "check":
				return app.Check(ctx)
			case "route":
				return app.EditRoutes(ctx)
			default:
				return app.EditServer(ctx)
			}
		})
	case "provider":
		if len(rest) == 0 {
			return errors.New("pakai: ccrgo provider add|edit|remove|list")
		}
		sub := rest[0]
		return withConfig("provider "+sub, rest[1:], func(path string) error {
			app := newCLI(path)
			ctx := context.Background()
			switch sub {
			case "add":
				return app.AddProvider(ctx)
			case "edit":
				return app.EditProvider(ctx)
			case "remove", "rm":
				return app.RemoveProvider(ctx)
			case "list", "ls":
				return app.Show(ctx)
			}
			return fmt.Errorf("subperintah provider tidak dikenal: %s", sub)
		})
	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil
	case "version", "-v", "--version":
		fmt.Println("ccrgo", currentVersion())
		return nil
	}
	return fmt.Errorf("perintah tidak dikenal: %s (lihat `ccrgo help`)", cmd)
}

// cmdMenu menampilkan menu interaktif, lalu menjalankan pilihan proses.
func cmdMenu(args []string) error {
	return withConfig("menu", args, func(path string) error {
		action, err := newCLI(path).Menu(context.Background())
		if err != nil {
			return err
		}
		switch action {
		case cli.ActionCode:
			return runCode(path, nil)
		case cli.ActionStart:
			return runServer(path, false)
		case cli.ActionStatus:
			return cmdStatus(path)
		case cli.ActionStop:
			return cmdStop(path)
		}
		return nil
	})
}

func cmdStart(args []string) error {
	fs := flag.NewFlagSet("start", flag.ContinueOnError)
	path := fs.String("config", config.DefaultPath(), "lokasi file config.json")
	debug := fs.Bool("debug", false, "tampilkan log debug")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return runServer(absPath(*path), *debug)
}

// withConfig mengurai opsi -config untuk sebuah perintah.
func withConfig(name string, args []string, fn func(path string) error) error {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	path := fs.String("config", config.DefaultPath(), "lokasi file config.json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("argumen tidak dikenal: %s", strings.Join(fs.Args(), " "))
	}
	return fn(absPath(*path))
}

// splitConfigFlag mengambil -config dari argumen `ccrgo code`; sisanya
// diteruskan apa adanya ke Claude Code.
func splitConfigFlag(args []string) (string, []string) {
	path := config.DefaultPath()
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case (a == "-config" || a == "--config") && i+1 < len(args):
			path = args[i+1]
			i++
		case strings.HasPrefix(a, "-config=") || strings.HasPrefix(a, "--config="):
			_, path, _ = strings.Cut(a, "=")
		default:
			rest = append(rest, a)
		}
	}
	return absPath(path), rest
}

// newCLI merangkai CLI interaktif dengan use case ConfigService.
func newCLI(path string) *cli.App {
	store := config.NewJSONFileRepository(path, nil)
	secrets := secret.NewDotEnvFile(secret.DefaultPath(path))
	httpClient := &http.Client{Timeout: 3 * time.Minute}
	llmClient := llm.NewRegistry().Register(provider.FormatOpenAI, openai.NewClient(httpClient))
	discovery := openai.NewDiscovery(&http.Client{Timeout: 20 * time.Second})
	svc := application.NewConfigService(store, secrets, discovery, llmClient)
	return cli.New(svc, cli.Options{In: os.Stdin, Out: os.Stdout, Accessible: os.Getenv("ACCESSIBLE") != ""})
}

func absPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}
