# rexctl (`rex-orch-cli`)

Host control-plane CLI for running workspace-isolated multi-agent [Pi](https://github.com/badlogic/pi-mono) and [Rex](https://superlogical.com) sessions inside Docker Sandbox (`sbx`) microVMs on Apple Silicon macOS.

## Why?

Running autonomous AI coding agents directly on your Mac exposes `~/.ssh`, cloud tokens, and unrelated repositories to prompt injection or runaway shell commands. `rexctl` confines `rex server`, agent shells, and `pi` subagents inside a per-workspace `sbx` microVM mounted **exclusively** to that workspace's directory, while keeping macOS, iPhone, and iPad Rex apps attached as thin clients.

```text
macOS Host / iOS / iPadOS (Thin Clients)
  ├── rexctl (Go CLI) ──▶ sbx microVM lifecycle & loopback ports (2222–2299)
  └── Rex App         ──▶ ssh://agent@127.0.0.1:<port>  or  Tailscale MagicDNS
                                   │
┌──────────────────────────────────▼──────────────────────────────────────┐
│ sbx microVM: rex-<ws> (mounted ONLY to <HOST_WORKSPACE_PATH>)           │
│   ├── rex server (workspace-scoped PTY multiplexer & status hooks)      │
│   ├── Pane 1: Lead Pi (rex-orchestrator skill, Tier-1 / Tier-2 router)  │
│   ├── Pane 2: Tier-2 Workers (pi / claude / codex / REPLs)              │
│   └── Pane 3: Deterministic Verification Gates (rex run --wait)         │
└─────────────────────────────────────────────────────────────────────────┘
```

## Prerequisites

* macOS (Apple Silicon) with Docker Desktop & `sbx` CLI
* `rex` CLI & Rex app on macOS
* `go` (1.24+) and OpenSSH (`ssh`, `ssh-keygen`, `ssh-add`, `ssh-keyscan`)

## Quick Start

### 1. Build & load the `sbx-rex-pi` microVM template
```bash
make build-template
```
This builds `templates/sbx-rex-pi/Dockerfile` (`linux/arm64`), verifies `sshd`, `pi`, `rex`, and `rex-orchestrator/SKILL.md`, and loads the image into `sbx` via `sbx template load`.

### 2. Install `rexctl`
```bash
make install   # installs bin/rexctl to ~/.local/bin/rexctl
```
Ensure `~/.local/bin` is on your `PATH`.

### 3. Start a sandboxed workspace
```bash
# Basic local workspace (auto-allocates loopback port 2222-2299)
rexctl up ~/projects/my-app

# Custom name + Tailscale MagicDNS for iPhone/iPad Rex
rexctl up ~/projects/my-app --name my-app --tailscale

# Bridge a host-running LLM (e.g., Ollama on :11434) into the microVM via single-port SSH reverse tunnel
rexctl up ~/projects/my-app --host-llm 11434 --host-llm-model llama3.2
```

### 4. Inspect, attach, and execute
```bash
rexctl ls                   # list workspaces, status, SSH port, and Tailscale URL
rexctl attach my-app        # open macOS Rex app (select host "my-app", not Local)
rexctl attach my-app --tty  # open interactive SSH shell directly in the workspace path
rexctl exec my-app -- git status
```

### 5. Stop or tear down
```bash
rexctl down my-app          # stop rex server & microVM (keeps port/key reservation)
rexctl down my-app --rm     # stop, remove microVM, unregister Rex host, free port & delete key
```

## Security Model

* **Single-directory mount:** Only the canonical workspace path is mounted into `rex-<ws>`. Host `~/.ssh`, cloud credentials, and `REX_SERVER` sockets are never mounted.
* **Loopback-only SSH & scoped keys:** `rexctl` binds `127.0.0.1:<port>` (never `0.0.0.0`) and generates a per-workspace Ed25519 keypair in `~/.config/rexctl/keys/`. Password and root SSH login are disabled.
* **Single-port `--host-llm` tunnel:** When `--host-llm` targets a local port/loopback URL, `rexctl` forwards only that single TCP port into the microVM (`127.0.0.1:<port>`) and terminates the tunnel on `rexctl down`.

## Development & Testing

```bash
make test           # run Go unit tests across all internal packages
make build          # build bin/rexctl
make validate-e2e   # run full macOS + sbx + rex + ssh E2E validation
```

## Specification

Architecture and feature specs live under [`.sdd/`](./.sdd/spec.md):
* [Constitution](./.sdd/constitution.md)
* [Roadmap](./.sdd/roadmap.md)
* [Host CLI (`rexctl`)](./.sdd/features/01-host-cli.md)
* [`sbx` MicroVM Template (`sbx-rex-pi`)](./.sdd/features/02-sbx-microvm-template.md)
* [Orchestrator Skill (`rex-orchestrator`)](./.sdd/features/03-orchestrator-skill.md)

## License

Licensed under the [Apache License, Version 2.0](./LICENSE).
