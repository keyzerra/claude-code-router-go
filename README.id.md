# Claude Code Router-go

[English](README.md) | **Bahasa Indonesia**

Pakai [Claude Code](https://docs.anthropic.com/en/docs/claude-code) dengan
provider LLM apa pun yang memakai format OpenAI: OpenRouter, DeepSeek, Groq,
Ollama, dan lainnya.

Claude Code Router-go (`ccrgo`) adalah server kecil di komputermu yang duduk di
antara Claude Code dan provider. Claude Code mengira sedang berbicara dengan
API Anthropic. `ccrgo` menerjemahkan permintaannya, memilih model lewat aturan
routing, lalu meneruskannya ke provider.

```
Claude Code  ──(format Anthropic)──►  ccrgo  ──(format OpenAI)──►  Provider
                                      routing + translator
```

Proyek ini adalah rewrite ke Go dari
[Claude Code Router](https://github.com/musistudio/claude-code-router) v1.0.49
karya musistudio, berupa satu file program tanpa perlu Node.js.

> [!NOTE]
> Ini proyek komunitas tidak resmi, tidak berafiliasi dengan Anthropic maupun
> pembuat Claude Code Router.

## Fitur

- API Anthropic Messages (`POST /v1/messages`), dengan dan tanpa streaming,
  serta `POST /v1/messages/count_tokens`.
- Penerjemahan ke OpenAI Chat Completions, termasuk tool call dan streaming.
- Proses berpikir model (`reasoning_content`) tampil sebagai blok `thinking`
  di Claude Code.
- Routing per skenario: **default**, **background** (permintaan kelas haiku),
  **think**, **longContext**, **webSearch**, `provider,model` langsung, atau
  tag model subagent.
- Setup interaktif yang membaca daftar model dari provider, jadi kamu tinggal
  memilih.
- `ccrgo code` menyalakan server di latar belakang bila perlu, lalu membuka
  Claude Code yang sudah terhubung.
- API key disimpan terpisah dari config, di file `.env` berizin `0600`.
- Membaca format `config.json` yang sama dengan Claude Code Router v1.0.49.

## Pasang

### Binary siap pakai

Unduh arsip untuk sistemmu dari
[halaman Releases](https://github.com/keyzerra/claude-code-router-go/releases),
ekstrak, lalu taruh `ccrgo` (atau `ccrgo.exe`) di folder yang ada di `PATH`.

Contoh di Linux dan macOS:

```bash
tar -xzf ccrgo_*_linux_amd64.tar.gz
sudo mv ccrgo /usr/local/bin/
ccrgo version
```

### Dengan Go

Butuh Go 1.25.8 atau lebih baru.

```bash
go install github.com/keyzerra/claude-code-router-go/cmd/ccrgo@latest
```

Program dipasang di `~/go/bin`. Kalau `ccrgo` tidak ditemukan, tambahkan
folder itu ke `PATH`:

```bash
echo 'export PATH="$HOME/go/bin:$PATH"' >> ~/.zshrc   # atau ~/.bashrc
```

### Claude Code

`ccrgo code` membutuhkan Claude Code:

```bash
npm install -g @anthropic-ai/claude-code
```

## Mulai cepat

### 1. Atur provider

```bash
ccrgo init
```

Wizard menanyakan:

1. **Provider**: nama bebas, base URL sampai `/v1` (misalnya
   `https://openrouter.ai/api/v1`), dan API key.
2. **Model**: `ccrgo` mengambil daftar model dari provider. Spasi = pilih,
   `/` = cari, Enter = selesai. Kalau provider tidak menyediakan daftar model,
   ketik namanya manual.
3. **Model default**: model yang dipakai untuk semua permintaan.

Port (`3456`) dan kunci akses (kosong) memakai nilai bawaan. Ubah nanti dengan
`ccrgo server`, dan atur route lain dengan `ccrgo route`.

### 2. Cek koneksi

```bash
ccrgo check
```

```
✓ openrouter terhubung
✓ Pesan uji berhasil: "halo"
```

### 3. Jalankan Claude Code

```bash
ccrgo code
```

Selesai. Argumen tambahan diteruskan ke Claude Code:

```bash
ccrgo code -p "jelaskan isi folder ini"                 # sekali jalan
ccrgo code --model "openrouter,deepseek/deepseek-chat"  # pilih model langsung
```

Menjalankan `claude` biasa tetap memakai akun Anthropic-mu seperti biasa.

Untuk melihat keputusan routing:

```bash
tail -f ~/.claude-code-router/ccrgo.log
```

## Perintah

| Perintah | Fungsi |
|---|---|
| `ccrgo` | Menu interaktif |
| `ccrgo init` | Setup pertama |
| `ccrgo code [argumen]` | Jalankan Claude Code lewat ccrgo (server menyala otomatis) |
| `ccrgo check` | Cek setiap provider dan kirim satu pesan uji |
| `ccrgo show` | Lihat config (API key tidak pernah ditampilkan) |
| `ccrgo provider add\|edit\|remove\|list` | Kelola provider |
| `ccrgo route` | Pilih model per route |
| `ccrgo server` | Ubah port dan kunci akses |
| `ccrgo start [-debug]` | Jalankan server di terminal ini |
| `ccrgo status` / `ccrgo stop` | Cek atau hentikan server latar belakang |
| `ccrgo version` | Tampilkan versi |

Semua perintah menerima `-config PATH`. Jalankan dengan `ACCESSIBLE=1` untuk
mode teks biasa (pembaca layar atau terminal sederhana).

## Config

| File | Isi |
|---|---|
| `~/.claude-code-router/config.json` | Provider, route, server. API key hanya ditulis sebagai rujukan, misalnya `$OPENROUTER_API_KEY`. |
| `~/.claude-code-router/.env` | API key asli (izin `0600`; jangan dibagikan) |
| `~/.claude-code-router/ccrgo.log` | Log server latar belakang |

Config juga bisa ditulis tangan; lihat [`config.example.json`](config.example.json)
dan penjelasan setiap kolom di [README bahasa Inggris](README.md#configuration).
Route yang kosong ikut route `default`.

### Tanpa `ccrgo code`

```bash
ccrgo start -config config.json
```

Di terminal lain:

```bash
ANTHROPIC_BASE_URL=http://127.0.0.1:3456 ANTHROPIC_AUTH_TOKEN=bebas ANTHROPIC_API_KEY= claude
```

`ANTHROPIC_AUTH_TOKEN` harus sama dengan `APIKEY` bila `APIKEY` diisi.

## Perbedaan dengan Claude Code Router

Didukung: proxy inti, semua skenario routing di atas, penghitungan token,
routing konteks panjang berdasarkan sesi, config dengan environment variable,
autentikasi API key, dan CLI interaktif.

Belum didukung:

- Format provider selain OpenAI Chat Completions (misalnya Gemini asli).
- Pindah otomatis ke provider lain saat permintaan gagal.
- UI web, status line, auto-update, image agent, custom router JavaScript, dan
  transformer khusus provider dari proyek aslinya.

Lokasi config (`~/.claude-code-router`) sama dengan proyek aslinya, jadi
keduanya bisa membaca `config.json` yang sama.

## Masalah yang sering muncul

| Gejala | Solusi |
|---|---|
| `ccrgo: command not found` | Tambahkan folder instalasi (`~/go/bin` untuk `go install`) ke `PATH`, lalu buka terminal baru |
| `config belum ada` | `ccrgo init` |
| `Claude Code belum terpasang` | `npm install -g @anthropic-ai/claude-code` |
| `ccrgo check`: daftar model tidak tersedia | Tidak masalah selama pesan uji berhasil |
| `provider ... membalas status 401` | API key provider salah: `ccrgo provider edit` |
| Error 401 dari ccrgo | `ANTHROPIC_AUTH_TOKEN` tidak sama dengan `APIKEY` (hanya bila tidak memakai `ccrgo code`) |
| `address already in use` | Port dipakai program lain: `ccrgo server` |
| `server gagal berjalan` | Lihat `~/.claude-code-router/ccrgo.log` |
| Jawaban lama atau kosong | Model penalaran berpikir dulu; pilih model lebih cepat dengan `ccrgo route` |
| Claude Code menampilkan biaya | Itu perkiraan Claude Code dengan harga Claude; biaya sebenarnya mengikuti provider |

## Kontribusi dan keamanan

Lihat [CONTRIBUTING.md](CONTRIBUTING.md) dan [SECURITY.md](SECURITY.md).

## Lisensi

[MIT](LICENSE). Berdasarkan Claude Code Router karya musistudio (MIT).
