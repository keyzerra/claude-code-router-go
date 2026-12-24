package cli

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// Show menampilkan ringkasan config. API key tidak pernah ditampilkan.
func (a *App) Show(ctx context.Context) error {
	if !a.svc.Exists() {
		return fmt.Errorf("config belum ada; jalankan `ccrgo init`")
	}
	doc, err := a.svc.Current(ctx)
	if err != nil {
		return err
	}
	label := func(s string) string { return styleDim.Render(fmt.Sprintf("%-10s", s)) }
	host := doc.Host
	if host == "" {
		host = "127.0.0.1"
	}
	server := fmt.Sprintf("http://%s:%d", host, doc.Port)
	if doc.APIKey != "" {
		server += styleDim.Render(" (pakai kunci akses)")
	}
	a.println(label("Config") + a.svc.Path())
	a.println(label("Server") + server)

	a.println()
	a.println(styleTitle.Render("Provider"))
	if len(doc.Providers) == 0 {
		a.println(styleDim.Render("  (belum ada)"))
	}
	for _, p := range doc.Providers {
		line := fmt.Sprintf("  %-12s %s", p.Name, styleDim.Render(hostOf(p.APIBaseURL)))
		if !strings.HasPrefix(p.APIKey, "$") {
			line += styleWarn.Render(" (key ditulis langsung di config)")
		}
		a.println(line)
		a.println(fmt.Sprintf("  %-12s %s", "", strings.Join(p.Models, ", ")))
	}

	a.println()
	a.println(styleTitle.Render("Route"))
	others := false
	for _, s := range routeInfo {
		v := doc.Routes[s]
		if v == "" {
			others = others || s != model.ScenarioDefault
			continue
		}
		a.println(fmt.Sprintf("  %-12s %s", s, strings.Replace(v, ",", " / ", 1)))
	}
	if others {
		a.println(styleDim.Render(fmt.Sprintf("  %-12s %s", "lainnya", "ikut default")))
	}
	return nil
}

// hostOf meringkas URL provider menjadi nama host saja.
func hostOf(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		return u.Host
	}
	return raw
}

// Check memeriksa koneksi ke setiap provider dan mengirim satu pesan uji.
func (a *App) Check(ctx context.Context) error {
	if !a.svc.Exists() {
		return fmt.Errorf("config belum ada; jalankan `ccrgo init`")
	}
	var rep *port.CheckReport
	err := a.busy(ctx, "Memeriksa koneksi...", func(ctx context.Context) error {
		var err error
		rep, err = a.svc.Check(ctx)
		return err
	})
	if err != nil {
		return err
	}
	for _, p := range rep.Providers {
		switch {
		case p.Err != nil:
			a.warn("%s: daftar model tidak tersedia (%v)", p.Name, p.Err)
		case len(p.MissingModels) > 0:
			a.warn("%s: model tidak ada di provider: %s", p.Name, strings.Join(p.MissingModels, ", "))
		default:
			a.ok("%s terhubung", p.Name)
		}
	}
	if rep.ReplyErr != nil {
		a.fail("Pesan uji gagal: %v", rep.ReplyErr)
		return fmt.Errorf("pesan uji gagal")
	}
	reply := rep.Reply
	if reply == "" {
		reply = "(kosong)"
	}
	a.ok("Pesan uji berhasil: %q", reply)
	return nil
}
