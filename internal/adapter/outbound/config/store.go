package config

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/keyzerra/claude-code-router-go/internal/domain/model"
	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// JSONFileRepository juga berperan sebagai port.ConfigStore (dipakai CLI).
var _ port.ConfigStore = (*JSONFileRepository)(nil)

// Path mengembalikan lokasi file config.
func (r *JSONFileRepository) Path() string { return r.path }

// Exists bernilai true bila file config sudah ada.
func (r *JSONFileRepository) Exists() bool {
	_, err := os.Stat(r.path)
	return err == nil
}

// Read membaca config TANPA mengganti $VAR, agar bisa disimpan kembali
// tanpa membocorkan isi environment variable ke file.
func (r *JSONFileRepository) Read(_ context.Context) (*port.ConfigDocument, error) {
	raw, err := os.ReadFile(r.path)
	if err != nil {
		return nil, fmt.Errorf("membaca config %s: %w", r.path, err)
	}
	var dto fileDTO
	if err := json.Unmarshal(raw, &dto); err != nil {
		return nil, fmt.Errorf("config %s tidak valid: %w", r.path, err)
	}
	return dto.document(), nil
}

// Write menyimpan config. Kunci lain yang sudah ada di file (misalnya
// pengaturan Claude Code Router asli yang tidak dipakai ccr-go) dipertahankan.
// File ditulis dengan izin 0600 lewat file sementara, agar tidak pernah
// setengah tertulis.
func (r *JSONFileRepository) Write(_ context.Context, doc *port.ConfigDocument) error {
	existing := map[string]json.RawMessage{}
	if raw, err := os.ReadFile(r.path); err == nil {
		if err := json.Unmarshal(raw, &existing); err != nil {
			return fmt.Errorf("config %s tidak valid, tidak ditimpa: %w", r.path, err)
		}
	}

	out := newObject(existing)
	out.set("HOST", doc.Host)
	out.set("PORT", doc.Port)
	out.set("APIKEY", doc.APIKey)
	out.set("API_TIMEOUT_MS", doc.APITimeoutMS)
	out.set("Providers", providersJSON(existing, doc.Providers))
	out.drop("providers") // penulisan alternatif disatukan menjadi "Providers"
	out.set("Router", routerJSON(existing["Router"], doc))

	data, err := out.marshal()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(r.path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(r.path), ".config-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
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
	return os.Rename(tmp.Name(), r.path)
}

func providersJSON(existing map[string]json.RawMessage, entries []port.ProviderEntry) []json.RawMessage {
	// Field tambahan per provider (misalnya "transformer" milik kode asli)
	// dipertahankan berdasarkan nama provider.
	old := map[string]map[string]json.RawMessage{}
	for _, key := range []string{"Providers", "providers"} {
		var list []map[string]json.RawMessage
		_ = json.Unmarshal(existing[key], &list)
		for _, p := range list {
			var name string
			_ = json.Unmarshal(p["name"], &name)
			old[name] = p
		}
	}
	out := make([]json.RawMessage, 0, len(entries))
	for _, e := range entries {
		obj := newObject(old[e.Name])
		obj.set("name", e.Name)
		obj.set("api_base_url", e.APIBaseURL)
		obj.set("api_key", e.APIKey)
		obj.set("models", e.Models)
		if e.Format != "" {
			obj.set("format", e.Format)
		}
		data, _ := obj.marshal()
		out = append(out, data)
	}
	return out
}

func routerJSON(existing json.RawMessage, doc *port.ConfigDocument) json.RawMessage {
	old := map[string]json.RawMessage{}
	_ = json.Unmarshal(existing, &old)
	obj := newObject(old)
	for _, s := range model.ConfigurableScenarios {
		if v := doc.Routes[s]; v != "" {
			obj.set(string(s), v)
		} else {
			obj.drop(string(s))
		}
	}
	if doc.LongContextThreshold > 0 {
		obj.set("longContextThreshold", doc.LongContextThreshold)
	}
	data, _ := obj.marshal()
	return data
}

// object adalah objek JSON yang urutan kuncinya terjaga: kunci yang di-set
// tampil lebih dulu sesuai urutan set, lalu kunci lama lainnya (urut abjad).
type object struct {
	keys   []string
	values map[string]json.RawMessage
}

func newObject(existing map[string]json.RawMessage) *object {
	o := &object{values: map[string]json.RawMessage{}}
	for k, v := range existing {
		o.values[k] = v
	}
	return o
}

func (o *object) set(key string, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	o.values[key] = data
	if !slices.Contains(o.keys, key) {
		o.keys = append(o.keys, key)
	}
}

func (o *object) drop(key string) {
	delete(o.values, key)
	o.keys = slices.DeleteFunc(o.keys, func(k string) bool { return k == key })
}

func (o *object) marshal() ([]byte, error) {
	order := append([]string(nil), o.keys...)
	var rest []string
	for k := range o.values {
		if !slices.Contains(order, k) {
			rest = append(rest, k)
		}
	}
	slices.Sort(rest)
	order = append(order, rest...)

	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, k := range order {
		if i > 0 {
			buf.WriteByte(',')
		}
		key, _ := json.Marshal(k)
		buf.Write(key)
		buf.WriteByte(':')
		buf.Write(o.values[k])
	}
	buf.WriteByte('}')
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, buf.Bytes(), "", "  "); err != nil {
		return nil, err
	}
	pretty.WriteByte('\n')
	return pretty.Bytes(), nil
}
