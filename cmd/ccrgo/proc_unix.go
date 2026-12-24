//go:build unix

package main

import (
	"os"
	"os/exec"
	"syscall"
)

// detach memisahkan proses server dari terminal, agar tidak ikut berhenti
// saat terminal ditutup atau Ctrl+C ditekan di Claude Code.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

// interrupt meminta server berhenti dengan rapi (seperti Ctrl+C).
func interrupt(p *os.Process) error { return p.Signal(os.Interrupt) }

// gracefulStop true: server menerima SIGINT, berhenti dengan rapi, lalu
// menghapus file PID-nya sendiri.
const gracefulStop = true
