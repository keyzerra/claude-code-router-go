// Package archtest memastikan aturan dependensi arsitektur hexagonal
// tidak dilanggar: ketergantungan hanya boleh mengarah ke dalam
// (adapter -> port -> application -> domain).
//
// Test ini membaca import setiap file Go (tanpa file _test.go), sehingga
// pelanggaran langsung ketahuan saat `go test ./...`.
package archtest

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/keyzerra/claude-code-router-go/"

// pkgImports mengembalikan import tiap paket di bawah internal/, dengan
// kunci path paket relatif (misalnya "internal/domain/routing").
func pkgImports(t *testing.T) map[string][]string {
	t.Helper()
	root := filepath.Join("..", "..")
	out := map[string][]string{}
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, filepath.Dir(path))
		pkg := filepath.ToSlash(rel)
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			out[pkg] = append(out[pkg], p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		t.Fatal("tidak ada paket yang terbaca")
	}
	return out
}

func layer(pkg string) string {
	switch {
	case strings.HasPrefix(pkg, "internal/domain"):
		return "domain"
	case strings.HasPrefix(pkg, "internal/port"):
		return "port"
	case strings.HasPrefix(pkg, "internal/application"):
		return "application"
	case strings.HasPrefix(pkg, "internal/adapter"):
		return "adapter"
	}
	return ""
}

// internalLayer mengembalikan lapisan dari sebuah import milik modul ini.
func internalLayer(imp string) (string, string, bool) {
	if !strings.HasPrefix(imp, module) {
		return "", "", false
	}
	pkg := strings.TrimPrefix(imp, module)
	return layer(pkg), pkg, true
}

// isThirdParty: import pihak luar selalu punya titik di elemen pertamanya
// (github.com/..., golang.org/...); standard library tidak.
func isThirdParty(imp string) bool {
	first, _, _ := strings.Cut(imp, "/")
	return strings.Contains(first, ".") && !strings.HasPrefix(imp, module)
}

// Paket standard library yang melakukan I/O atau terikat teknologi,
// sehingga dilarang di domain dan application.
var ioPackages = []string{"net/http", "os", "os/exec", "database/sql", "io/fs", "path/filepath", "syscall"}

func TestDomainIsPure(t *testing.T) {
	for pkg, imports := range pkgImports(t) {
		if layer(pkg) != "domain" {
			continue
		}
		for _, imp := range imports {
			if l, _, ok := internalLayer(imp); ok && l != "domain" {
				t.Errorf("%s meng-import %s (domain hanya boleh bergantung pada domain)", pkg, imp)
			}
			if isThirdParty(imp) {
				t.Errorf("%s meng-import library pihak luar %s", pkg, imp)
			}
			for _, banned := range ioPackages {
				if imp == banned {
					t.Errorf("%s meng-import %s (domain tidak boleh melakukan I/O)", pkg, imp)
				}
			}
		}
	}
}

func TestPortDependsOnlyOnDomain(t *testing.T) {
	for pkg, imports := range pkgImports(t) {
		if layer(pkg) != "port" {
			continue
		}
		for _, imp := range imports {
			if l, _, ok := internalLayer(imp); ok && l != "domain" && l != "port" {
				t.Errorf("%s meng-import %s (port hanya boleh bergantung pada domain)", pkg, imp)
			}
		}
	}
}

func TestApplicationDoesNotKnowAdapters(t *testing.T) {
	for pkg, imports := range pkgImports(t) {
		if layer(pkg) != "application" {
			continue
		}
		for _, imp := range imports {
			if l, _, ok := internalLayer(imp); ok && l == "adapter" {
				t.Errorf("%s meng-import adapter %s", pkg, imp)
			}
			if isThirdParty(imp) {
				t.Errorf("%s meng-import library pihak luar %s", pkg, imp)
			}
			for _, banned := range ioPackages {
				if imp == banned {
					t.Errorf("%s meng-import %s (application tidak boleh melakukan I/O langsung)", pkg, imp)
				}
			}
		}
	}
}

func TestAdaptersDoNotDependOnEachOther(t *testing.T) {
	for pkg, imports := range pkgImports(t) {
		if layer(pkg) != "adapter" {
			continue
		}
		for _, imp := range imports {
			l, target, ok := internalLayer(imp)
			if !ok {
				continue
			}
			if l == "application" {
				t.Errorf("%s meng-import application %s (adapter harus lewat port)", pkg, imp)
			}
			if l == "adapter" && !strings.HasPrefix(pkg, target) && !strings.HasPrefix(target, pkg) {
				t.Errorf("%s meng-import adapter lain %s", pkg, imp)
			}
		}
	}
}
