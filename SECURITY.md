# Security Policy

## Reporting a vulnerability

Please **do not** open a public issue for security problems.

Report them privately through GitHub's
[private vulnerability reporting](https://github.com/keyzerra/claude-code-router-go/security/advisories/new).
Include the version (`ccrgo version`), your operating system, and steps to
reproduce. You should get a reply within 7 days.

## Supported versions

Only the latest release receives security fixes.

## How ccrgo handles secrets

- Provider API keys entered through `ccrgo init` or `ccrgo provider` are stored in
  `~/.claude-code-router/.env` with file mode `0600`. `config.json` only holds a
  reference such as `$OPENROUTER_API_KEY`.
- `ccrgo show` and the logs never print API keys.
- When `APIKEY` in the config is empty, the server only listens on `127.0.0.1`,
  even if `HOST` is set to something else. Set `APIKEY` before exposing the
  server to other machines.
