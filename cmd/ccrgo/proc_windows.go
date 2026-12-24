//go:build windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

// detach menaruh server di process group sendiri, agar Ctrl+C di jendela
// Claude Code tidak ikut menghentikan server.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

// interrupt: Windows tidak mendukung sinyal Ctrl+C antarproses lewat os,
// jadi proses dihentikan paksa.
func interrupt(p *os.Process) error { return p.Kill() }

// gracefulStop false: proses yang dihentikan paksa tidak sempat menghapus
// file PID-nya sendiri, jadi `ccrgo stop` yang menghapusnya.
const gracefulStop = false
