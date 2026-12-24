package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/huh/v2"

	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// Route yang bisa diatur, sesuai aturan routing di domain.
var routeInfo = []model.Scenario{
	model.ScenarioDefault,
	model.ScenarioBackground,
	model.ScenarioThink,
	model.ScenarioLongContext,
	model.ScenarioWebSearch,
}

// Init adalah setup pertama: provider, lalu model default. Port dan kunci
// akses memakai nilai bawaan (bisa diubah lewat `ccrgo server`).
func (a *App) Init(ctx context.Context) error {
	doc, err := a.svc.Current(ctx)
	if err != nil {
		return err
	}
	if a.svc.Exists() {
		proceed := true
		if err := a.run(ctx, huh.NewGroup(
			huh.NewConfirm().
				Title("Config sudah ada. Tambah atau ganti provider?").
				Affirmative("Lanjut").Negative("Batal").
				Value(&proceed),
		)); err != nil {
			return err
		}
		if !proceed {
			return ErrCancelled
		}
	}

	in, err := a.providerForm(ctx, doc, nil)
	if err != nil {
		return err
	}
	routes, err := a.routesForm(ctx, previewWith(doc, in), false)
	if err != nil {
		return err
	}
	if err := a.svc.SaveProvider(ctx, in, routes); err != nil {
		return err
	}
	a.ok("Tersimpan. Lanjut: %s lalu %s", styleTitle.Render("ccrgo check"), styleTitle.Render("ccrgo code"))
	return nil
}

// AddProvider menambah provider baru.
func (a *App) AddProvider(ctx context.Context) error {
	doc, err := a.svc.Current(ctx)
	if err != nil {
		return err
	}
	in, err := a.providerForm(ctx, doc, nil)
	if err != nil {
		return err
	}
	return a.saveProvider(ctx, doc, in)
}

// EditProvider mengubah provider yang sudah ada.
func (a *App) EditProvider(ctx context.Context) error {
	doc, err := a.svc.Current(ctx)
	if err != nil {
		return err
	}
	name, err := a.pickProvider(ctx, doc, "Ubah provider mana?")
	if err != nil {
		return err
	}
	existing, _, _ := doc.Provider(name)
	in, err := a.providerForm(ctx, doc, &existing)
	if err != nil {
		return err
	}
	return a.saveProvider(ctx, doc, in)
}

// saveProvider menyimpan provider, dan meminta route bila diperlukan:
// config baru belum punya route default, atau perubahan provider membuat
// route lama menunjuk model yang sudah tidak ada (domain yang menilai).
func (a *App) saveProvider(ctx context.Context, doc *port.ConfigDocument, in port.ProviderInput) error {
	preview := previewWith(doc, in)
	_, _, buildErr := preview.Build()

	var routes map[model.Scenario]string
	var err error
	if buildErr != nil {
		a.warn("Route perlu diatur: %v", buildErr)
		routes, err = a.routesForm(ctx, preview, false)
	} else {
		askRoutes := false
		if err = a.run(ctx, huh.NewGroup(
			huh.NewConfirm().Title("Atur route sekarang?").
				Affirmative("Ya").Negative("Nanti").
				Value(&askRoutes),
		)); err == nil && askRoutes {
			routes, err = a.routesForm(ctx, preview, true)
		}
	}
	if err != nil {
		return err
	}
	if err := a.svc.SaveProvider(ctx, in, routes); err != nil {
		return err
	}
	a.ok("Provider %s disimpan", in.Name)
	return nil
}

// RemoveProvider menghapus provider setelah konfirmasi.
func (a *App) RemoveProvider(ctx context.Context) error {
	doc, err := a.svc.Current(ctx)
	if err != nil {
		return err
	}
	name, err := a.pickProvider(ctx, doc, "Hapus provider mana?")
	if err != nil {
		return err
	}
	sure := false
	if err := a.run(ctx, huh.NewGroup(
		huh.NewConfirm().Title("Hapus "+name+"?").
			Affirmative("Hapus").Negative("Batal").
			Value(&sure),
	)); err != nil {
		return err
	}
	if !sure {
		return ErrCancelled
	}
	if err := a.svc.RemoveProvider(ctx, name); err != nil {
		return err
	}
	a.ok("Provider %s dihapus", name)
	return nil
}

// EditRoutes mengatur model untuk setiap route.
func (a *App) EditRoutes(ctx context.Context) error {
	doc, err := a.svc.Current(ctx)
	if err != nil {
		return err
	}
	if len(doc.Providers) == 0 {
		return errors.New("belum ada provider; tambahkan provider dulu")
	}
	routes, err := a.routesForm(ctx, doc, true)
	if err != nil {
		return err
	}
	if err := a.svc.SetRoutes(ctx, routes); err != nil {
		return err
	}
	a.ok("Route disimpan")
	return nil
}

// EditServer mengatur port dan kunci akses ccr-go.
func (a *App) EditServer(ctx context.Context) error {
	if err := a.serverForm(ctx); err != nil {
		return err
	}
	a.ok("Disimpan, berlaku setelah server dijalankan ulang")
	return nil
}

// providerForm menanyakan data provider. existing != nil berarti mengubah.
func (a *App) providerForm(ctx context.Context, doc *port.ConfigDocument, existing *port.ProviderEntry) (port.ProviderInput, error) {
	var in port.ProviderInput
	keyDesc := ""
	title := "Provider baru"
	if existing != nil {
		in.Name, in.BaseURL = existing.Name, existing.APIBaseURL
		keyDesc = "Kosongkan untuk memakai key lama."
		title = "Ubah " + existing.Name
	}

	var fields []huh.Field
	if existing == nil {
		fields = append(fields, huh.NewInput().
			Title("Nama").
			Placeholder("openrouter").
			Value(&in.Name).
			Validate(func(s string) error {
				s = strings.TrimSpace(s)
				switch {
				case s == "":
					return errors.New("nama wajib diisi")
				case strings.Contains(s, ","):
					return errors.New("nama tidak boleh berisi koma")
				}
				if _, _, dup := doc.Provider(s); dup {
					return errors.New("nama sudah dipakai")
				}
				return nil
			}))
	}
	fields = append(fields,
		huh.NewInput().
			Title("Base URL").
			Placeholder("https://openrouter.ai/api/v1").
			Value(&in.BaseURL).
			Validate(func(s string) error {
				s = strings.TrimSpace(s)
				if !strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://") {
					return errors.New("harus diawali http:// atau https://")
				}
				return nil
			}),
		huh.NewInput().
			Title("API key").
			Description(keyDesc).
			EchoMode(a.secretEcho()).
			Value(&in.APIKey).
			Validate(func(s string) error {
				if existing == nil && strings.TrimSpace(s) == "" {
					return errors.New("API key wajib diisi (untuk Ollama isi apa saja)")
				}
				return nil
			}),
	)
	if err := a.run(ctx, huh.NewGroup(fields...).Title(title)); err != nil {
		return in, err
	}
	in.Name = strings.TrimSpace(in.Name)
	in.BaseURL = a.svc.NormalizeBaseURL(in.BaseURL)

	// Ambil daftar model dari provider; key lama dipakai bila tidak diganti.
	key := in.APIKey
	if key == "" && existing != nil {
		key = existing.APIKey
	}
	var available []string
	discoverErr := a.busy(ctx, "Mengambil daftar model...", func(ctx context.Context) error {
		var err error
		available, err = a.svc.DiscoverModels(ctx, in.BaseURL, key)
		return err
	})
	if errors.Is(discoverErr, context.Canceled) {
		return in, ErrCancelled
	}

	var selected []string
	if existing != nil {
		selected = append(selected, existing.Models...)
	}
	if discoverErr == nil {
		models, err := a.pickModels(ctx, available, selected)
		if err != nil {
			return in, err
		}
		in.Models = models
		return in, nil
	}

	a.warn("Daftar model tidak tersedia (%v)", discoverErr)
	manual := strings.Join(selected, ", ")
	if err := a.run(ctx, huh.NewGroup(
		huh.NewInput().
			Title("Nama model").
			Description("Pisahkan dengan koma.").
			Placeholder("deepseek-chat").
			Value(&manual).
			Validate(func(s string) error {
				if len(splitList(s)) == 0 {
					return errors.New("minimal satu model")
				}
				return nil
			}),
	)); err != nil {
		return in, err
	}
	in.Models = splitList(manual)
	return in, nil
}

// pickModels menampilkan daftar model untuk dipilih (bisa dicari dengan /).
func (a *App) pickModels(ctx context.Context, available, selected []string) ([]string, error) {
	options := make([]huh.Option[string], 0, len(available))
	for _, m := range available {
		options = append(options, huh.NewOption(m, m).Selected(slices.Contains(selected, m)))
	}
	// Tanpa Validate: huh menampilkan pesan error multiselect sejak awal,
	// sebelum pengguna memilih apa pun. Pilihan kosong ditanyakan ulang.
	for {
		var chosen []string
		err := a.run(ctx, huh.NewGroup(
			huh.NewMultiSelect[string]().
				Title(fmt.Sprintf("Pilih model (%d tersedia)", len(available))).
				Description("Spasi = pilih, Enter = selesai").
				Options(options...).
				Filterable(true).
				Height(min(len(options)+2, 12)).
				Value(&chosen),
		))
		if err != nil || len(chosen) > 0 {
			return chosen, err
		}
		a.warn("Pilih minimal satu model")
	}
}

// routesForm menanyakan model untuk route. Bila all false, hanya route
// default yang ditanyakan; route lain yang menunjuk model yang sudah tidak
// ada dikosongkan (ikut default). Bila all true, route lain ditampilkan
// satu baris per route (← → untuk mengganti pilihan).
func (a *App) routesForm(ctx context.Context, doc *port.ConfigDocument, all bool) (map[model.Scenario]string, error) {
	var options []huh.Option[string]
	for _, p := range doc.Providers {
		for _, m := range p.Models {
			options = append(options, huh.NewOption(p.Name+" / "+m, p.Name+","+m))
		}
	}
	if len(options) == 0 {
		return nil, errors.New("belum ada model yang bisa dipilih untuk route")
	}
	values := map[model.Scenario]*string{}
	var fields []huh.Field
	for _, s := range routeInfo {
		v := doc.Routes[s]
		if !containsValue(options, v) {
			v = ""
		}
		values[s] = &v
		if s == model.ScenarioDefault {
			if v == "" {
				v = options[0].Value
			}
			fields = append(fields, huh.NewSelect[string]().
				Title("Model default").
				Options(options...).
				Value(&v))
			continue
		}
		if !all {
			continue
		}
		opts := append([]huh.Option[string]{huh.NewOption("ikut default", "")}, options...)
		fields = append(fields, huh.NewSelect[string]().
			Title(string(s)).
			Inline(true).
			Options(opts...).
			Value(&v))
	}
	if err := a.run(ctx, huh.NewGroup(fields...)); err != nil {
		return nil, err
	}
	out := map[model.Scenario]string{}
	for s, v := range values {
		if all || s == model.ScenarioDefault || (*v == "" && doc.Routes[s] != "") {
			out[s] = *v
		}
	}
	return out, nil
}

// serverForm menanyakan port dan kunci akses, lalu menyimpannya.
func (a *App) serverForm(ctx context.Context) error {
	doc, err := a.svc.Current(ctx)
	if err != nil {
		return err
	}
	portText := strconv.Itoa(doc.Port)
	apiKey := doc.APIKey
	if err := a.run(ctx, huh.NewGroup(
		huh.NewInput().
			Title("Port").
			Value(&portText).
			Validate(func(s string) error {
				n, err := strconv.Atoi(strings.TrimSpace(s))
				if err != nil || n < 1 || n > 65535 {
					return errors.New("isi angka 1–65535")
				}
				return nil
			}),
		huh.NewInput().
			Title("Kunci akses (opsional)").
			Value(&apiKey),
	).Title("Server")); err != nil {
		return err
	}
	port, _ := strconv.Atoi(strings.TrimSpace(portText))
	return a.svc.SetServer(ctx, port, apiKey)
}

// pickProvider menampilkan daftar provider untuk dipilih.
func (a *App) pickProvider(ctx context.Context, doc *port.ConfigDocument, title string) (string, error) {
	if len(doc.Providers) == 0 {
		return "", errors.New("belum ada provider")
	}
	var opts []huh.Option[string]
	for _, p := range doc.Providers {
		opts = append(opts, huh.NewOption(fmt.Sprintf("%s (%d model)", p.Name, len(p.Models)), p.Name))
	}
	var name string
	err := a.run(ctx, huh.NewGroup(huh.NewSelect[string]().Title(title).Options(opts...).Value(&name)))
	return name, err
}

// previewWith menghasilkan salinan config yang sudah berisi provider baru,
// untuk menyusun pilihan route sebelum disimpan.
func previewWith(doc *port.ConfigDocument, in port.ProviderInput) *port.ConfigDocument {
	preview := doc.Clone()
	entry := port.ProviderEntry{Name: in.Name, APIBaseURL: in.BaseURL, APIKey: "(baru)", Models: in.Models}
	if old, i, ok := preview.Provider(in.Name); ok {
		entry.APIKey, entry.Format = old.APIKey, old.Format
		preview.Providers[i] = entry
	} else {
		preview.Providers = append(preview.Providers, entry)
	}
	return preview
}

func containsValue(opts []huh.Option[string], v string) bool {
	for _, o := range opts {
		if o.Value == v {
			return true
		}
	}
	return false
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
