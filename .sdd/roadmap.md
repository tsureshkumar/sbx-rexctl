# Roadmap: `rex-orch-cli`

**Parent Spec:** [spec.md](./spec.md) | **Constitution:** [constitution.md](./constitution.md)

---

## Milestone Overview

| Phase | Milestone | Feature Spec | Exit Criteria |
| --- | --- | --- | --- |
| **Phase 1** | `sbx-rex-pi` MicroVM Template & Skill Baking | [02-sbx-microvm-template.md](./features/02-sbx-microvm-template.md), [03-orchestrator-skill.md](./features/03-orchestrator-skill.md) | `linux/arm64` template builds; `rex`, `pi`, `sshd -t`, `settings.json`, and `SKILL.md` verified. |
| **Phase 2** | `rexctl` Host Control-Plane CLI (Go) | [01-host-cli.md](./features/01-host-cli.md) | All 5 subcommands (`up`, `attach`, `ls`, `exec`, `down`) implemented with unit tests using fake `sbx`/`rex` runners. |
| **Phase 3** | End-to-End Multi-Workspace & 3-Pane Validation | All features | Two isolated workspaces running; zero host `rex`/`pi` processes; 3-pane workflow + Mac/iOS attach + `down --rm` verified. |

---

## Phase 1: MicroVM Base Template & Pi Wiring

* **1.1 Author `sbx-rex-pi` `Dockerfile`:** Install `openssh-server`, `git`, `jq`, `ripgrep`, `tmux`, `python3`, Node.js, `/usr/local/bin/rex`, and `@mariozechner/pi-coding-agent`.
* **1.2 Harden SSH & Pre-Configure Pi:** Write `/etc/ssh/sshd_config.d/99-rexctl.conf` (key-only, `AllowUsers agent`), pre-populate `/home/agent/.pi/agent/settings.json` (`defaultProvider`, `defaultModel`), and run `rex skill setup` as `agent`.
* **1.3 Bake `rex-orchestrator/SKILL.md`:** Install skill into `/home/agent/.pi/skills/rex-orchestrator/SKILL.md` covering Tier-1/Tier-2 routing, `.agent-bus/`, TUI readiness, and `rex run --wait` gates.
* **1.4 Template Build Verification:** Build `sbx-rex-pi` (`linux/arm64`) and verify `rex --version`, `pi --version`, `sshd -t`, and non-interactive `pi` startup.

---

## Phase 2: Host CLI (`rexctl` in Go)

* **2.1 Go Module & CLI Skeleton:** Initialize `github.com/tsureshkumar/incubate/rex-orch-cli` (`cmd/rexctl/main.go`, `internal/cli` with `--config`, `--json`, `--verbose`).
* **2.2 State Registry (`internal/config`):** Implement `~/.config/rexctl/workspaces.json` (v1) load/validate/atomic-save.
* **2.3 Port Pool & SSH Keys (`internal/ports`, `internal/sshkeys`):** Implement `2222–2299` loopback port allocation/reconciliation and per-workspace Ed25519 keypair generation.
* **2.4 Runner Abstractions (`internal/sbx`, `internal/rexclient`):** Implement `sbx.Runner` and `rexclient.Client` interfaces + real exec implementations.
* **2.5 Subcommands & Unit Test Suite:** Implement `up`, `attach`, `ls`, `exec`, `down` with unit tests covering idempotent `up`, path conflicts, port exhaustion, orphan/missing reconciliation, and `--rm` cleanup.

---

## Phase 3: End-to-End Validation

* **3.1 Multi-Workspace Provisioning:** Run `rexctl up ~/ws-alpha` and `rexctl up ~/ws-beta --tailscale`; verify `rexctl ls` shows ports `2222`, `2223` and Tailscale MagicDNS URL for `ws-beta`.
* **3.2 Isolation & Security Audit:**
  * Confirm `pgrep -fl "rex server|pi"` returns nothing on macOS host.
  * Confirm inside `rexctl exec ws-alpha -- ...` that host `~/.ssh` and `~/ws-beta` are unreachable.
  * Confirm password SSH auth is rejected and workspace key auth succeeds on `127.0.0.1:2222`.
* **3.3 3-Pane Orchestration & Lifecycle:**
  * Attach Mac Rex (`rexctl attach ws-alpha --gui`) and iPhone/iPad Rex (Tailscale URL for `ws-beta`).
  * Execute 3-pane flow: Lead `pi` (Pane 1) -> Tier-2 worker (Pane 2) -> `rex run --wait` gate (Pane 3).
  * Verify closing Mac Rex leaves panes alive inside `sbx`; verify `rexctl down ws-alpha --rm` stops `rex server`, removes the microVM, and frees port `2222`.
