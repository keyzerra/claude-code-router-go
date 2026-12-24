package main

import "runtime/debug"

// version diisi saat rilis lewat -ldflags "-X main.version=v0.1.0"
// (dilakukan otomatis oleh GoReleaser).
var version = ""

// currentVersion mengembalikan versi program. Bila tidak diisi saat build,
// versi diambil dari informasi modul (berlaku untuk `go install ...@v0.1.0`).
func currentVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
