# Contributing

Thanks for your interest in Claude Code Router-go.

## Development setup

You need Go 1.25.8 or newer.

```bash
git clone https://github.com/keyzerra/claude-code-router-go.git
cd claude-code-router-go
go test ./...
go run ./cmd/ccrgo help
```

## Before opening a pull request

```bash
gofmt -l .          # must print nothing
go vet ./...
go test -race ./...
```

CI runs the same checks on Linux and macOS, and builds on Windows.

## Architecture rules

The code follows a hexagonal (ports and adapters) layout:

```
internal/domain       business rules, no dependencies outside the domain
internal/port         interfaces between the core and the outside world
internal/application  use cases
internal/adapter      HTTP server, CLI, config files, provider clients
cmd/ccrgo             wiring (the only place adapters are created)
```

Dependencies may only point inward: adapter → port → application → domain.
`internal/archtest` fails the build if an import breaks this rule, so new code
has to respect it.

## Commit messages

Use a short summary line in the imperative mood, for example
`Add Gemini provider format`. Explain the reason in the body when it is not
obvious.

## Language

Code comments and the interactive CLI are currently in Indonesian. Issues and
pull requests are welcome in English or Indonesian.
