# Changelog

All notable changes are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Go rewrite of Claude Code Router v1.0.49 with a hexagonal architecture.
- Anthropic Messages API server (`/v1/messages`, streaming, `count_tokens`)
  that translates requests to OpenAI Chat Completions providers.
- Routing scenarios: default, background, think, longContext, webSearch, and
  explicit `provider,model` selection; subagent model tags.
- Reasoning output from providers converted to Anthropic `thinking` blocks.
- Interactive CLI (`ccrgo`): setup wizard, provider and route management,
  connection check, background server, and `ccrgo code` to launch Claude Code.
- API keys stored separately in `~/.claude-code-router/.env` (mode 0600).
- `ccrgo version`.
