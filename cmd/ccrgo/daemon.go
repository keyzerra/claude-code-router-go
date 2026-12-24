package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// File pendukung di folder yang sama dengan config.
func pidPath(configPath string) string { return filepath.Join(filepath.Dir(configPath), "ccrgo.pid") }
func logPath(configPath string) string { return filepath.Join(filepath.Dir(configPath), "ccrgo.log") }

func writePID(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0o600)
}

// removePID hanya menghapus file PID milik proses ini.
func removePID(path string) {
	if pid, err := readPID(path); err == nil && pid == os.Getpid() {
		os.Remove(path)
	}
}

func readPID(path string) (int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(data)))
}

// clientAddr adalah alamat yang dipakai client untuk menghubungi server.
func clientAddr(s port.ServerSettings) string {
	host := s.Host
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(s.Port))
}

// serverUp bernilai true bila ccr-go menjawab di alamat tersebut.
func serverUp(addr string) bool {
	client := &http.Client{Timeout: time.Second}
	resp, err := client.Get(addr + "/health")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var body struct {
		Service string `json:"service"`
	}
	return resp.StatusCode == http.StatusOK &&
		json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&body) == nil &&
		body.Service == "ccr-go"
}

// startBackground menjalankan `ccrgo start` sebagai proses terpisah yang
// tetap hidup setelah perintah ini selesai. Log ditulis ke ccrgo.log.
func startBackground(configPath, addr string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	logFile, err := os.OpenFile(logPath(configPath), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer logFile.Close()

	cmd := exec.Command(exe, "start", "-config", configPath)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	deadline := time.After(10 * time.Second)
	tick := time.NewTicker(150 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-exited:
			return fmt.Errorf("server gagal berjalan:\n%s", tail(logPath(configPath), 5))
		case <-deadline:
			return fmt.Errorf("server belum menjawab setelah 10 detik; lihat %s", logPath(configPath))
		case <-tick.C:
			if serverUp(addr) {
				return nil
			}
		}
	}
}

// tail mengambil beberapa baris terakhir sebuah file.
func tail(path string, n int) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func cmdStatus(configPath string) error {
	cfg, err := loadServerConfig(context.Background(), configPath, quietLogger())
	if err != nil {
		return err
	}
	addr := clientAddr(cfg.Server)
	if !serverUp(addr) {
		fmt.Println("✗ ccr-go tidak berjalan di", addr)
		return nil
	}
	fmt.Println("✓ ccr-go berjalan di", addr)
	return nil
}

func cmdStop(configPath string) error {
	pid, err := readPID(pidPath(configPath))
	if errors.Is(err, os.ErrNotExist) {
		fmt.Println("ccr-go tidak berjalan")
		return nil
	}
	if err != nil {
		return err
	}
	proc, err := os.FindProcess(pid)
	if err == nil {
		err = interrupt(proc)
	}
	if err != nil {
		os.Remove(pidPath(configPath)) // file PID basi: prosesnya sudah tidak ada
		fmt.Println("ccr-go tidak berjalan (file PID lama dibersihkan)")
		return nil
	}
	if !gracefulStop {
		os.Remove(pidPath(configPath))
	}
	for range 50 {
		if _, err := os.Stat(pidPath(configPath)); errors.Is(err, os.ErrNotExist) {
			fmt.Println("✓ ccr-go dihentikan")
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("ccr-go (pid %d) belum berhenti setelah 5 detik", pid)
}
