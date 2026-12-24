// Package cli adalah inbound adapter kedua (di samping HTTP): antarmuka
// baris perintah interaktif untuk mengatur ccr-go, dibangun dengan
// charm.land/huh.
//
// Adapter ini hanya mengenal port.ConfigService. Semua aturan (provider
// valid, route menunjuk model yang terdaftar, dan seterusnya) tetap
// diperiksa domain, sehingga CLI tidak mungkin menyimpan config yang salah.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"charm.land/huh/v2"
	"charm.land/huh/v2/spinner"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/term"

	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// ErrCancelled dikembalikan bila pengguna membatalkan form (Esc / Ctrl+C).
var ErrCancelled = errors.New("dibatalkan")

// Action adalah pilihan menu yang dikerjakan di luar adapter ini
// (menjalankan server atau Claude Code).
type Action string

// Pilihan menu yang dikembalikan ke pemanggil.
const (
	ActionNone   Action = ""
	ActionCode   Action = "code"
	ActionStart  Action = "start"
	ActionStatus Action = "status"
	ActionStop   Action = "stop"
)

// App adalah CLI interaktif.
type App struct {
	svc        port.ConfigService
	in         io.Reader
	out        io.Writer
	accessible bool
	// plainSecrets: input bukan terminal (misalnya pipe), sehingga API key
	// tidak bisa dibaca tersembunyi dan dibaca sebagai teks biasa.
	plainSecrets bool
}

// Options mengatur input/output CLI.
type Options struct {
	In  io.Reader
	Out io.Writer
	// Accessible memakai mode teks biasa tanpa tampilan penuh
	// (untuk pembaca layar, terminal sederhana, atau input dari pipe).
	Accessible bool
}

// New membuat CLI.
func New(svc port.ConfigService, opt Options) *App {
	a := &App{svc: svc, in: opt.In, out: opt.Out, accessible: opt.Accessible}
	if a.out == nil {
		a.out = io.Discard
	}
	if a.accessible && a.in != nil && !isTerminal(a.in) {
		// huh membuat pembaca baru untuk setiap pertanyaan. Membaca per byte
		// memastikan tidak ada jawaban berikutnya yang ikut tertelan.
		a.in = oneByteReader{a.in}
		a.plainSecrets = true
	}
	return a
}

func isTerminal(r io.Reader) bool {
	f, ok := r.(interface{ Fd() uintptr })
	return ok && term.IsTerminal(f.Fd())
}

type oneByteReader struct{ r io.Reader }

func (o oneByteReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	return o.r.Read(p[:1])
}

// secretEcho menyembunyikan API key saat diketik, bila memungkinkan.
func (a *App) secretEcho() huh.EchoMode {
	if a.plainSecrets {
		return huh.EchoModeNormal
	}
	return huh.EchoModePassword
}

// Gaya teks hasil.
var (
	styleOK    = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	styleErr   = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	styleWarn  = lipgloss.NewStyle().Foreground(lipgloss.Color("11"))
	styleDim   = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleTitle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
)

func (a *App) println(v ...any) { lipgloss.Fprintln(a.out, v...) }

func (a *App) ok(format string, v ...any) {
	a.println(styleOK.Render("✓ ") + fmt.Sprintf(format, v...))
}

func (a *App) fail(format string, v ...any) {
	a.println(styleErr.Render("✗ ") + fmt.Sprintf(format, v...))
}

func (a *App) warn(format string, v ...any) {
	a.println(styleWarn.Render("! ") + fmt.Sprintf(format, v...))
}

// run menjalankan form dengan tema dan mode yang sama di semua tempat.
func (a *App) run(ctx context.Context, groups ...*huh.Group) error {
	form := huh.NewForm(groups...).
		WithTheme(huh.ThemeFunc(huh.ThemeCharm)).
		WithAccessible(a.accessible)
	if a.accessible {
		form = form.WithInput(a.in).WithOutput(a.out)
	}
	err := form.RunWithContext(ctx)
	if errors.Is(err, huh.ErrUserAborted) || errors.Is(err, context.Canceled) {
		return ErrCancelled
	}
	return err
}

// busy menampilkan spinner selama action berjalan. Bila spinner tidak bisa
// tampil (misalnya output tidak ke terminal), action tetap dijalankan.
func (a *App) busy(ctx context.Context, title string, action func(context.Context) error) error {
	var actionErr error
	ran := false
	sp := spinner.New().Title(title).WithAccessible(a.accessible)
	if a.accessible {
		sp = sp.WithOutput(a.out)
	}
	err := sp.
		Context(ctx).
		ActionWithErr(func(ctx context.Context) error {
			ran = true
			actionErr = action(ctx)
			return nil
		}).
		Run()
	if err != nil && !ran {
		a.println(styleDim.Render(title))
		return action(ctx)
	}
	if err != nil {
		return err
	}
	return actionErr
}

// Menu menampilkan menu utama. Pilihan yang mengubah config dikerjakan
// langsung; pilihan yang menjalankan proses dikembalikan sebagai Action.
func (a *App) Menu(ctx context.Context) (Action, error) {
	if !a.svc.Exists() {
		a.println(styleTitle.Render("Belum ada config, mulai setup dulu."))
		if err := a.Init(ctx); err != nil {
			return ActionNone, err
		}
		a.println()
	}
	for {
		choice, err := a.choose(ctx, "ccr-go",
			huh.NewOption("Jalankan Claude Code", "code"),
			huh.NewOption("Cek koneksi", "check"),
			huh.NewOption("Lihat config", "show"),
			huh.NewOption("Provider ›", "provider"),
			huh.NewOption("Route", "route"),
			huh.NewOption("Server ›", "server"),
			huh.NewOption("Keluar", "exit"),
		)
		if err != nil {
			return ActionNone, err
		}
		switch choice {
		case "provider":
			choice, err = a.choose(ctx, "Provider",
				huh.NewOption("Tambah", "provider-add"),
				huh.NewOption("Ubah", "provider-edit"),
				huh.NewOption("Hapus", "provider-remove"),
				huh.NewOption("‹ Kembali", "back"),
			)
		case "server":
			choice, err = a.choose(ctx, "Server",
				huh.NewOption("Status", "status"),
				huh.NewOption("Jalankan di terminal ini", "start"),
				huh.NewOption("Hentikan", "stop"),
				huh.NewOption("Port & kunci akses", "server-edit"),
				huh.NewOption("‹ Kembali", "back"),
			)
		}
		if errors.Is(err, ErrCancelled) {
			continue // Ctrl+C di submenu kembali ke menu utama
		}
		if err != nil {
			return ActionNone, err
		}
		switch choice {
		case "code", "start", "status", "stop":
			return Action(choice), nil
		case "exit":
			return ActionNone, nil
		case "back":
			continue
		}
		var stepErr error
		switch choice {
		case "show":
			stepErr = a.Show(ctx)
		case "provider-add":
			stepErr = a.AddProvider(ctx)
		case "provider-edit":
			stepErr = a.EditProvider(ctx)
		case "provider-remove":
			stepErr = a.RemoveProvider(ctx)
		case "route":
			stepErr = a.EditRoutes(ctx)
		case "server-edit":
			stepErr = a.EditServer(ctx)
		case "check":
			stepErr = a.Check(ctx)
		}
		switch {
		case errors.Is(stepErr, ErrCancelled):
			a.warn("%v", stepErr)
		case stepErr != nil:
			a.fail("%v", stepErr)
		}
		a.println()
	}
}

// choose menampilkan satu daftar pilihan.
func (a *App) choose(ctx context.Context, title string, opts ...huh.Option[string]) (string, error) {
	var v string
	err := a.run(ctx, huh.NewGroup(huh.NewSelect[string]().Title(title).Options(opts...).Value(&v)))
	return v, err
}
