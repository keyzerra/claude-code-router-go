//go:build !unix && !windows

package main

import (
	"os"
	"os/exec"
)

func detach(*exec.Cmd) {}

// interrupt: Windows tidak mendukung sinyal Ctrl+C antarproses lewat os,
// jadi proses dihentikan paksa.
func interrupt(p *os.Process) error { return p.Kill() }

// gracefulStop false: proses yang dihentikan paksa tidak sempat menghapus
// file PID-nya sendiri, jadi `ccrgo stop` yang menghapusnya.
const gracefulStop = false
