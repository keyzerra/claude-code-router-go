# Claude Code Router-go

[![CI](https://github.com/keyzerra/claude-code-router-go/actions/workflows/ci.yml/badge.svg)](https://github.com/keyzerra/claude-code-router-go/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/keyzerra/claude-code-router-go)](https://github.com/keyzerra/claude-code-router-go/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**English** | [Bahasa Indonesia](README.id.md)

Use [Claude Code](https://docs.anthropic.com/en/docs/claude-code) with any
OpenAI-compatible LLM provider: OpenRouter, DeepSeek, Groq, Ollama, and others.

Claude Code Router-go (`ccrgo`) is a small local server that sits between
Claude Code and your provider. Claude Code believes it is talking to the
Anthropic API. `ccrgo` translates each request, picks a model based on routing
rules, and forwards it to the provider.

```
Claude Code  ──(Anthropic format)──►  ccrgo  ──(OpenAI format)──►  Provider
                                      routing + translation
```

It is a Go rewrite of [Claude Code Router](https://github.com/musistudio/claude-code-router)
v1.0.49 by musistudio, shipped as a single binary with no Node.js runtime.

> [!NOTE]
> This is an unofficial community project. It is not affiliated with or
> endorsed by Anthropic or by the authors of Claude Code Router.

> [!NOTE]
> The interactive CLI is currently in Indonesian. Commands and flags are the
> same in every language, and this README covers every step.

## Features

- Anthropic Messages API (`POST /v1/messages`), streaming and non-streaming,
  plus `POST /v1/messages/count_tokens`.
- Translation to OpenAI Chat Completions, including tool calls and streaming.
- Reasoning output from providers (`reasoning_content`) shown as Claude Code
  `thinking` blocks.
- Routing by scenario: **default**, **background** (haiku-class requests),
  **think**, **longContext**, **webSearch**, an explicit `provider,model`, or a
  subagent model tag.
- Interactive setup: reads the model list from your provider, so you pick
  models instead of typing them.
- `ccrgo code` starts the server in the background if needed and launches
  Claude Code already pointed at it.
- API keys stored apart from the config, in a `0600` `.env` file.
- Reads the same `config.json` format as Claude Code Router v1.0.49.

## Install

### Prebuilt binary

Download the archive for your system from the
[Releases page](https://github.com/keyzerra/claude-code-router-go/releases),
extract it, and put `ccrgo` (or `ccrgo.exe`) in a folder on your `PATH`.

Linux and macOS example:

```bash
tar -xzf ccrgo_*_linux_amd64.tar.gz
sudo mv ccrgo /usr/local/bin/
ccrgo version
```

### With Go

Requires Go 1.25.8 or newer.

```bash
go install github.com/keyzerra/claude-code-router-go/cmd/ccrgo@latest
```

The binary goes to `~/go/bin`. If `ccrgo` is not found afterwards, add that
folder to your `PATH`:

```bash
echo 'export PATH="$HOME/go/bin:$PATH"' >> ~/.bashrc   # or ~/.zshrc
```

### Claude Code

`ccrgo code` needs Claude Code installed:

```bash
npm install -g @anthropic-ai/claude-code
```

## Quick start

### 1. Set up a provider

```bash
ccrgo init
```

The wizard asks for:

1. **Provider**: a name of your choice, the base URL up to `/v1` (for example
   `https://openrouter.ai/api/v1`), and the API key.
2. **Models**: `ccrgo` fetches the provider's model list. Press space to select
   models, `/` to search, Enter to finish. If the provider has no model list,
   type the names instead.
3. **Default model**: the model used for every request.

The server uses port `3456` and no access key by default. Change them later
with `ccrgo server`, and set the other routes with `ccrgo route`.

### 2. Check the connection

```bash
ccrgo check
```

```
✓ openrouter terhubung
✓ Pesan uji berhasil: "halo"
```

(`terhubung` means connected; the second line is the reply to a test message.)

### 3. Run Claude Code

```bash
ccrgo code
```

That's it. Extra arguments are passed to Claude Code:

```bash
ccrgo code -p "explain this folder"                     # one-shot
ccrgo code --model "openrouter,deepseek/deepseek-chat"  # pick a model directly
```

Running `claude` on its own still uses your normal Anthropic account.

To watch routing decisions:

```bash
tail -f ~/.claude-code-router/ccrgo.log
```

```
msg="request routed" requested=claude-sonnet-4 routed_to=openrouter,deepseek/deepseek-chat scenario=default
```

## Commands

| Command | Description |
|---|---|
| `ccrgo` | Interactive menu |
| `ccrgo init` | First-time setup |
| `ccrgo code [args]` | Launch Claude Code through ccrgo (starts the server if needed) |
| `ccrgo check` | Test each provider and send one test message |
| `ccrgo show` | Show the config (never prints API keys) |
| `ccrgo provider add\|edit\|remove\|list` | Manage providers |
| `ccrgo route` | Choose a model per route |
| `ccrgo server` | Change port and access key |
| `ccrgo start [-debug]` | Run the server in the foreground |
| `ccrgo status` / `ccrgo stop` | Check or stop the background server |
| `ccrgo version` | Print the version |

Every command accepts `-config PATH`. Set `ACCESSIBLE=1` for a plain-text mode
that works with screen readers and simple terminals.

## Configuration

| File | Contents |
|---|---|
| `~/.claude-code-router/config.json` | Providers, routes, server settings. API keys appear only as references such as `$OPENROUTER_API_KEY`. |
| `~/.claude-code-router/.env` | The API keys themselves (mode `0600`; never share this file) |
| `~/.claude-code-router/ccrgo.log` | Log of the background server |

You can also write the config by hand. See
[`config.example.json`](config.example.json):

```jsonc
{
  "PORT": 3456,
  "APIKEY": "",                 // access key clients must send; empty = local only
  "API_TIMEOUT_MS": 600000,
  "Providers": [
    {
      "name": "deepseek",
      "api_base_url": "https://api.deepseek.com/chat/completions",
      "api_key": "$DEEPSEEK_API_KEY",   // read from the environment or .env
      "models": ["deepseek-chat", "deepseek-reasoner"]
    }
  ],
  "Router": {
    "default":     "deepseek,deepseek-chat",      // normal requests
    "background":  "deepseek,deepseek-chat",      // haiku-class requests
    "think":       "deepseek,deepseek-reasoner",  // thinking enabled
    "longContext": "deepseek,deepseek-chat",      // above longContextThreshold tokens
    "longContextThreshold": 60000,
    "webSearch":   "deepseek,deepseek-chat"       // requests using web search
  }
}
```

Routes left empty fall back to `default`.

### Without `ccrgo code`

```bash
ccrgo start -config config.json
```

In another terminal:

```bash
ANTHROPIC_BASE_URL=http://127.0.0.1:3456 ANTHROPIC_AUTH_TOKEN=any-value ANTHROPIC_API_KEY= claude
```

`ANTHROPIC_AUTH_TOKEN` must equal `APIKEY` when `APIKEY` is set.
`curl http://127.0.0.1:3456/health` returns `{"service":"ccr-go","status":"ok"}`.

## Differences from Claude Code Router

Supported: the core proxy, all routing scenarios above, token counting,
session-aware long-context routing, config with environment variables, API key
authentication, and an interactive CLI.

Not supported (yet):

- Provider formats other than OpenAI Chat Completions (for example native
  Gemini).
- Fallback to another provider when a request fails.
- Web UI, status line, auto-update, image agent, custom router JavaScript, and
  the provider-specific transformers of the original.

The config file location (`~/.claude-code-router`) is the same as the original
project, so both can read the same `config.json`.

## Troubleshooting

| Symptom | Fix |
|---|---|
| `ccrgo: command not found` | Add the install folder (`~/go/bin` for `go install`) to `PATH` and open a new terminal |
| `config belum ada` (no config yet) | Run `ccrgo init` |
| `Claude Code belum terpasang` (Claude Code not installed) | `npm install -g @anthropic-ai/claude-code` |
| `ccrgo check` cannot list models | Fine if the test message succeeds; some providers have no `/models` endpoint |
| `provider ... membalas status 401` | The provider API key is wrong: `ccrgo provider edit` |
| 401 from ccrgo itself | `ANTHROPIC_AUTH_TOKEN` does not match `APIKEY` (only when not using `ccrgo code`) |
| `address already in use` | Another program uses the port: `ccrgo server` |
| `server gagal berjalan` (server failed to start) | See `~/.claude-code-router/ccrgo.log` |
| Slow or empty answers | Reasoning models spend tokens thinking first; pick a faster model with `ccrgo route` |
| Claude Code shows a cost | That is Claude Code's estimate at Claude prices; your provider bills its own rates |

## Project layout

```
cmd/ccrgo/                 wiring: subcommands, background server, Claude Code launcher
internal/domain/           business rules: model, message, provider, routing
internal/port/             interfaces between the core and adapters
internal/application/      use cases: MessageService, ConfigService
internal/adapter/inbound/  HTTP server (Anthropic format), interactive CLI
internal/adapter/outbound/ config files, .env, session cache, tokenizer, OpenAI client
internal/archtest/         test that enforces the hexagonal dependency rule
```

See [CONTRIBUTING.md](CONTRIBUTING.md) to work on the code and
[SECURITY.md](SECURITY.md) to report a vulnerability.

## Acknowledgements

Based on [Claude Code Router](https://github.com/musistudio/claude-code-router)
by musistudio (MIT). The interactive CLI uses
[huh](https://github.com/charmbracelet/huh) by Charm.

## License

[MIT](LICENSE)
