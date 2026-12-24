package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// fakeService adalah port.ConfigService palsu yang mencatat pemanggilan.
type fakeService struct {
	exists      bool
	doc         *port.ConfigDocument
	models      []string
	discoverErr error
	saveErr     error
	report      *port.CheckReport

	savedIn     *port.ProviderInput
	savedRoutes map[model.Scenario]string
	setRoutes   map[model.Scenario]string
	removed     string
	serverPort  int
	serverKey   string
	discoverKey string
}

func (f *fakeService) Path() string { return "/cfg/config.json" }
func (f *fakeService) Exists() bool { return f.exists }
func (f *fakeService) Current(context.Context) (*port.ConfigDocument, error) {
	if f.doc == nil {
		return &port.ConfigDocument{Port: 3456, Routes: map[model.Scenario]string{}}, nil
	}
	return f.doc.Clone(), nil
}
func (f *fakeService) NormalizeBaseURL(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/") + "/chat/completions"
}
func (f *fakeService) DiscoverModels(_ context.Context, _, key string) ([]string, error) {
	f.discoverKey = key
	return f.models, f.discoverErr
}
func (f *fakeService) SaveProvider(_ context.Context, in port.ProviderInput, routes map[model.Scenario]string) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	f.savedIn, f.savedRoutes, f.exists = &in, routes, true
	return nil
}
func (f *fakeService) RemoveProvider(_ context.Context, name string) error {
	f.removed = name
	return nil
}
func (f *fakeService) SetRoutes(_ context.Context, r map[model.Scenario]string) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	f.setRoutes = r
	return nil
}
func (f *fakeService) SetServer(_ context.Context, port int, key string) error {
	f.serverPort, f.serverKey = port, key
	return nil
}
func (f *fakeService) Check(context.Context) (*port.CheckReport, error) { return f.report, nil }

func existingDoc() *port.ConfigDocument {
	return &port.ConfigDocument{
		Port: 3456,
		Providers: []port.ProviderEntry{
			{Name: "tagflow", APIBaseURL: "https://x.test/v1/chat/completions", APIKey: "$TAGFLOW_API_KEY", Models: []string{"m1", "m2"}},
		},
		Routes: map[model.Scenario]string{model.ScenarioDefault: "tagflow,m1"},
	}
}

// newTestApp menjalankan CLI dalam mode accessible dengan jawaban dari teks,
// satu jawaban per baris, seperti pengguna mengetik lalu menekan Enter.
func newTestApp(svc *fakeService, answers ...string) (*App, *bytes.Buffer) {
	out := &bytes.Buffer{}
	in := strings.NewReader(strings.Join(answers, "\n") + "\n")
	return New(svc, Options{In: in, Out: out, Accessible: true}), out
}

func TestInitNewConfig(t *testing.T) {
	svc := &fakeService{models: []string{"a", "b", "c"}}
	app, out := newTestApp(svc,
		"tagflow", "https://x.test/v1/", "kunci-rahasia", // provider
		"2", "3", "0", // pilih model b dan c
		"2", // model default = c
	)
	if err := app.Init(context.Background()); err != nil {
		t.Fatalf("Init: %v\n%s", err, out)
	}
	in := svc.savedIn
	if in == nil || in.Name != "tagflow" || in.APIKey != "kunci-rahasia" ||
		in.BaseURL != "https://x.test/v1/chat/completions" || strings.Join(in.Models, ",") != "b,c" {
		t.Fatalf("provider tersimpan salah: %+v", in)
	}
	if len(svc.savedRoutes) != 1 || svc.savedRoutes[model.ScenarioDefault] != "tagflow,c" {
		t.Errorf("init hanya menanyakan route default, dapat %v", svc.savedRoutes)
	}
	if svc.serverPort != 0 {
		t.Errorf("init tidak lagi menanyakan server, dapat port %d", svc.serverPort)
	}
	if svc.discoverKey != "kunci-rahasia" {
		t.Errorf("daftar model harus diminta dengan key yang diketik, dapat %q", svc.discoverKey)
	}
	if !strings.Contains(out.String(), "Tersimpan") {
		t.Errorf("pesan selesai tidak muncul:\n%s", out)
	}
}

func TestProviderFormRejectsInvalidInputThenAccepts(t *testing.T) {
	svc := &fakeService{exists: true, doc: existingDoc(), models: []string{"x"}}
	app, out := newTestApp(svc,
		"", "a,b", "tagflow", "baru", // nama kosong, berkoma, sudah dipakai, lalu benar
		"ftp://salah", "https://baru.test", // URL salah lalu benar
		"", "k", // API key kosong lalu diisi
		"1", "0", // pilih model x
		"n", // tidak mengatur route sekarang
	)
	if err := app.AddProvider(context.Background()); err != nil {
		t.Fatalf("AddProvider: %v\n%s", err, out)
	}
	text := out.String()
	for _, msg := range []string{"nama wajib diisi", "tidak boleh berisi koma", "nama sudah dipakai", "harus diawali http", "API key wajib diisi"} {
		if !strings.Contains(text, msg) {
			t.Errorf("pesan validasi %q tidak muncul", msg)
		}
	}
	if svc.savedIn == nil || svc.savedIn.Name != "baru" || svc.savedRoutes != nil {
		t.Errorf("hasil salah: %+v routes=%v", svc.savedIn, svc.savedRoutes)
	}
}

func TestManualModelsWhenDiscoveryFails(t *testing.T) {
	svc := &fakeService{exists: true, doc: existingDoc(), discoverErr: errors.New("status 404")}
	app, out := newTestApp(svc, "ollama", "http://localhost:11434/v1", "ollama", "qwen, llama3 ,", "n")
	if err := app.AddProvider(context.Background()); err != nil {
		t.Fatalf("AddProvider: %v\n%s", err, out)
	}
	if !strings.Contains(out.String(), "status 404") {
		t.Error("alasan gagal mengambil daftar model harus ditampilkan")
	}
	if got := strings.Join(svc.savedIn.Models, ","); got != "qwen,llama3" {
		t.Errorf("model manual = %q", got)
	}
}

func TestEditProviderKeepsKeyAndForcesRoutesWhenNeeded(t *testing.T) {
	svc := &fakeService{exists: true, doc: existingDoc(), models: []string{"m1", "m2", "m3"}}
	// m1 (dipakai route default) dibatalkan pilihannya, sehingga domain
	// menolak route lama dan form route wajib muncul.
	app, out := newTestApp(svc,
		"1",                 // pilih provider tagflow
		"https://x.test/v1", // URL
		"",                  // API key kosong = pakai key lama
		"1", "3", "0",       // m1 dimatikan, m3 dinyalakan -> m2, m3
		"2", // model default = m3
	)
	if err := app.EditProvider(context.Background()); err != nil {
		t.Fatalf("EditProvider: %v\n%s", err, out)
	}
	if svc.discoverKey != "$TAGFLOW_API_KEY" {
		t.Errorf("key lama harus dipakai untuk daftar model, dapat %q", svc.discoverKey)
	}
	if svc.savedIn.APIKey != "" || strings.Join(svc.savedIn.Models, ",") != "m2,m3" {
		t.Errorf("hasil ubah salah: %+v", svc.savedIn)
	}
	if !strings.Contains(out.String(), "Route perlu diatur") || svc.savedRoutes[model.ScenarioDefault] != "tagflow,m3" {
		t.Errorf("form route harus dipaksa muncul; routes=%v\n%s", svc.savedRoutes, out)
	}
}

func TestRemoveProvider(t *testing.T) {
	svc := &fakeService{exists: true, doc: existingDoc()}
	app, _ := newTestApp(svc, "1", "n")
	if err := app.RemoveProvider(context.Background()); !errors.Is(err, ErrCancelled) || svc.removed != "" {
		t.Errorf("menjawab tidak harus membatalkan, err=%v removed=%q", err, svc.removed)
	}
	app, _ = newTestApp(svc, "1", "y")
	if err := app.RemoveProvider(context.Background()); err != nil || svc.removed != "tagflow" {
		t.Errorf("err=%v removed=%q", err, svc.removed)
	}
}

func TestEditRoutesShowsDomainError(t *testing.T) {
	svc := &fakeService{exists: true, doc: existingDoc(), saveErr: errors.New("route menunjuk model yang tidak terdaftar")}
	app, _ := newTestApp(svc, "1", "1", "1", "1", "1")
	if err := app.EditRoutes(context.Background()); err == nil || !strings.Contains(err.Error(), "tidak terdaftar") {
		t.Errorf("error domain harus diteruskan, err=%v", err)
	}
	svc.saveErr = nil
	app, _ = newTestApp(svc, "2", "3", "1", "1", "1")
	if err := app.EditRoutes(context.Background()); err != nil {
		t.Fatal(err)
	}
	if svc.setRoutes[model.ScenarioDefault] != "tagflow,m2" || svc.setRoutes[model.ScenarioBackground] != "tagflow,m2" {
		t.Errorf("routes = %v", svc.setRoutes)
	}
}

func TestShowNeverPrintsSecret(t *testing.T) {
	doc := existingDoc()
	doc.Providers = append(doc.Providers, port.ProviderEntry{Name: "lama", APIBaseURL: "https://l.test", APIKey: "sk-rahasia-langsung", Models: []string{"x"}})
	svc := &fakeService{exists: true, doc: doc}
	app, out := newTestApp(svc)
	if err := app.Show(context.Background()); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if strings.Contains(text, "sk-rahasia-langsung") {
		t.Error("API key yang ditulis langsung tidak boleh ditampilkan")
	}
	if strings.Contains(text, "$TAGFLOW_API_KEY") {
		t.Error("rujukan key tidak perlu ditampilkan")
	}
	for _, want := range []string{"x.test", "m1, m2", "(key ditulis langsung di config)", "tagflow / m1", "ikut default"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q tidak muncul di:\n%s", want, text)
		}
	}
	if err := New(&fakeService{}, Options{Accessible: true}).Show(context.Background()); err == nil {
		t.Error("Show tanpa config harus error")
	}
}

func TestCheckOutput(t *testing.T) {
	svc := &fakeService{exists: true, report: &port.CheckReport{
		Providers: []port.ProviderCheck{
			{Name: "baik", ModelsFound: 5},
			{Name: "kurang", ModelsFound: 2, MissingModels: []string{"hilang"}},
			{Name: "tanpa-list", Err: errors.New("status 404")},
		},
		DefaultRoute: "baik,m",
		Reply:        "Halo",
	}}
	app, out := newTestApp(svc)
	if err := app.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"baik terhubung", "kurang: model tidak ada di provider: hilang", "tanpa-list: daftar model tidak tersedia (status 404)", `Pesan uji berhasil: "Halo"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("%q tidak muncul di:\n%s", want, out)
		}
	}
	svc.report.ReplyErr = errors.New("401")
	app, _ = newTestApp(svc)
	if err := app.Check(context.Background()); err == nil {
		t.Error("pesan uji gagal harus mengembalikan error")
	}
}

func TestMenu(t *testing.T) {
	svc := &fakeService{exists: true, doc: existingDoc()}
	// Lihat config, Provider > Kembali, lalu Keluar.
	app, out := newTestApp(svc, "3", "4", "4", "7")
	action, err := app.Menu(context.Background())
	if err != nil || action != ActionNone {
		t.Fatalf("action=%q err=%v", action, err)
	}
	if !strings.Contains(out.String(), "tagflow / m1") {
		t.Error("pilihan Lihat config tidak dijalankan")
	}
	app, _ = newTestApp(svc, "1")
	if action, _ := app.Menu(context.Background()); action != ActionCode {
		t.Errorf("pilihan pertama harus ActionCode, dapat %q", action)
	}
	// Server > Hentikan dikembalikan ke pemanggil.
	app, _ = newTestApp(svc, "6", "3")
	if action, _ := app.Menu(context.Background()); action != ActionStop {
		t.Errorf("Server > Hentikan harus ActionStop, dapat %q", action)
	}
}

func TestMenuServerEdit(t *testing.T) {
	svc := &fakeService{exists: true, doc: existingDoc()}
	app, out := newTestApp(svc, "6", "4", "4000", "", "7") // Server > Port & kunci, lalu Keluar
	if _, err := app.Menu(context.Background()); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if svc.serverPort != 4000 {
		t.Errorf("port = %d", svc.serverPort)
	}
}

func TestForcedRoutesClearStaleRoutes(t *testing.T) {
	doc := existingDoc()
	doc.Routes[model.ScenarioBackground] = "tagflow,m2"
	doc.Routes[model.ScenarioThink] = "tagflow,m1"
	svc := &fakeService{exists: true, doc: doc, models: []string{"m1", "m3"}}
	// m2 dimatikan: route background menunjuk model yang hilang.
	app, out := newTestApp(svc, "1", "https://x.test/v1", "", "2", "0", "1")
	if err := app.EditProvider(context.Background()); err != nil {
		t.Fatalf("EditProvider: %v\n%s", err, out)
	}
	got := svc.savedRoutes
	if got[model.ScenarioDefault] != "tagflow,m1" {
		t.Errorf("default = %q", got[model.ScenarioDefault])
	}
	if v, ok := got[model.ScenarioBackground]; !ok || v != "" {
		t.Errorf("route background yang basi harus dikosongkan, dapat %v", got)
	}
	if _, ok := got[model.ScenarioThink]; ok {
		t.Errorf("route think yang masih benar tidak boleh disentuh, dapat %v", got)
	}
}

func TestPickModelsAsksAgainWhenEmpty(t *testing.T) {
	svc := &fakeService{exists: true, doc: existingDoc(), models: []string{"x", "y"}}
	app, out := newTestApp(svc, "baru", "https://b.test", "k", "0", "2", "0", "n")
	if err := app.AddProvider(context.Background()); err != nil {
		t.Fatalf("AddProvider: %v\n%s", err, out)
	}
	if !strings.Contains(out.String(), "Pilih minimal satu model") || strings.Join(svc.savedIn.Models, ",") != "y" {
		t.Errorf("pilihan kosong harus ditanya ulang; models=%v\n%s", svc.savedIn.Models, out)
	}
}
