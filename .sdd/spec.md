# System Design Document: CLI-Driven Sandboxed Multi-Agent Orchestration (`cli` + `sbx` + `rex` + `pi`)

**Author:** Sureshkumar Thangavel (`tsureshkumar`)

**Date:** December 9, 2026

**Status:** Draft — Ready for Implementation

**Target Platform:** macOS Host (Apple Silicon) + Docker Sandbox (`sbx`) Linux Runtime + Rex Multiplexer + Pi Coding Agent (`pi`)

### Derived SDD Structure
* **Constitution:** [constitution.md](./constitution.md)
* **Roadmap:** [roadmap.md](./roadmap.md)
* **Features:**
  * [01-host-cli.md](./features/01-host-cli.md) — Host Control-Plane CLI (`rexctl` in Go)
  * [02-sbx-microvm-template.md](./features/02-sbx-microvm-template.md) — `sbx` MicroVM Template (`sbx-rex-pi`)
  * [03-orchestrator-skill.md](./features/03-orchestrator-skill.md) — Orchestrator Skill & Coordination (`rex-orchestrator`)

---

## 1. Context & Problem Statement

Running autonomous AI coding and operational agents directly on a primary workstation exposes host credentials (`~/.ssh`, cloud tokens, personal files) and system state to prompt injection, hallucinated shell commands, and runaway multi-agent loops. Conversely, purely headless background subagent frameworks lack live visual observability, interactive TUI/REPL steering, cross-harness execution (combining `pi`, Claude Code, Codex, and interactive debuggers), and mobile/tablet remote supervision.

This document specifies a **thin-client, sandbox-isolated multi-agent architecture** controlled through a unified host CLI (`rexctl` / wrapper CLI). Every project workspace executes inside a dedicated Docker Sandbox (`sbx`) running its own workspace-scoped **Rex server daemon** and **Pi (`pi`) agent fleet**, while the macOS host and mobile devices attach strictly as thin GUI/terminal clients.

---

## 2. Goals & Non-Goals

### Goals

1. **Strict Host Isolation:** Eliminate direct agent execution on the macOS host; confine all Rex daemons, shell sessions, and agent processes inside workspace-scoped `sbx` containers mounted exclusively to the target workspace path.
2. **Unified Host CLI Lifecycle (`cli`):** Provide a single command-line entrypoint on macOS to provision, start, attach, inspect, route ports/Tailscale nodes, and tear down workspace sandboxes without manual Docker or SSH boilerplate.
3. **Dual-Tier Subagent Execution:** Support both silent, in-process Pi subagents for fast ephemeral tasks (Tier 1) and Rex pane-backed subagents for stateful, long-running, cross-vendor, or human-supervised workflows (Tier 2).
4. **Multi-Device Remote Supervision:** Enable seamless attachment from the macOS Rex desktop app (via local loopback SSH) and iPhone/iPad Rex clients (via embedded Tailscale MagicDNS) across multiple concurrent project sandboxes.
5. **Deterministic Verification Gates:** Enforce non-LLM exit-code gates (`rex run --wait`) between agent delegation stages to prevent compounding errors and unbounded retry loops.

### Non-Goals

* Building a custom terminal emulator or replacing Rex's multiplexer protocol.
* Multi-tenant cloud orchestration or shared multi-user RBAC across remote hosts (this design targets single-operator multi-workspace isolation).
* Domain-specific ETL parsers or task-specific directory schemas (workspaces remain general-purpose).

---

## 3. System Architecture

### 3.1 High-Level Component Topology

```text
┌────────────────────────────────────────────────────────────────────────────┐
│ Operator Control Plane (macOS Host & iOS/iPadOS Clients)                   │
│                                                                            │
│   ┌───────────────────────┐   ┌─────────────────────────────────────────┐  │
│   │  Host CLI (cli)       │   │  Rex GUI Clients (Mac / iPhone / iPad)  │  │
│   │  • Manages sbx life-  │   │  • Mac: ssh://agent@127.0.0.1:<PORT>    │  │
│   │    cycle & port map   │   │  • Mobile: https://<ws>.<tailnet>.ts.net│  │
│   └───────────┬───────────┘   └────────────────────┬────────────────────┘  │
└───────────────┼────────────────────────────────────┼───────────────────────┘
                │ sbx run / stop / exec              │ SSH / Tailscale Stream
┌───────────────▼────────────────────────────────────▼───────────────────────┐
│ Docker Sandbox: sbx-<workspace> (Mounted ONLY to <HOST_WORKSPACE_PATH>)      │
│                                                                            │
│  ┌──────────────────────────────────────────────────────────────────────┐  │
│  │ Workspace-Scoped Rex Daemon (rex server)                             │  │
│  │  • Exposes local Unix socket ($REX_SERVER) inside sbx                 │  │
│  │  • Tracks live pane state (working / waiting / idle)                 │  │
│  └──────┬───────────────────────────┬───────────────────────────┬───────┘  │
│         │                           │                           │          │
│  ┌──────▼──────────┐         ┌──────▼──────────┐         ┌──────▼───────┐  │
│  │ Pane 1 (Lead)   │         │ Pane 2 (Worker) │         │ Pane 3 (Gate)│  │
│  │ Orchestrator Pi │         │ Tier-2 Subagent │         │ Verification │  │
│  │  • Plans &      │         │  • Pi / Claude /│         │  • Deterministic│
│  │    dispatches   │         │    Codex / REPL │         │    test/lint │  │
│  │  • Tier-1 Pi    │         │  • Live TUI &   │         │  • rex run   │  │
│  │    subagents    │         │    keyboard     │         │    --wait    │  │
│  └─────────────────┘         └─────────────────┘         └──────────────┘  │
└────────────────────────────────────────────────────────────────────────────┘

```

### 3.2 Component Responsibilities

| Component | Location | Responsibility |
| --- | --- | --- |
| **Host CLI (`cli`)** | macOS Host (`~/.local/bin/`) | Deterministic control plane for creating, starting, stopping, listing, and attaching to `sbx` Rex workspaces; allocates collision-free local SSH ports and registers hosts in Rex. |
| **Docker Sandbox (`sbx`)** | Isolated Linux VM/Container | Enforces filesystem mount boundary (single workspace directory), network namespace isolation, and process containment. |
| **Rex Server (`rex`)** | Inside `sbx` | Manages persistent terminal sessions, virtual PTY grids, pane splits (`rex split`), keystroke/command injection (`rex send`), blocking command execution (`rex run --wait`), and Tailscale ingress. |
| **Pi Agent (`pi`)** | Inside `sbx` Rex Panes | Primary reasoning and execution engine; uses installed Rex skill + status hooks to spawn Tier-2 panes or runs native in-process Tier-1 subagents. |
| **Rex GUI Clients** | macOS, iPhone, iPad | Thin presentation layer rendering panes, surfacing tab status badges, and allowing direct human intervention or prompt approval. |

---

## 4. Detailed Design

### 4.1 Sandbox Base Image (`sbx-rex-pi`)

To eliminate cold-start setup friction and prevent interactive TUI hangs when spawning subagents, the custom `sbx` template image bakes in all runtime dependencies:

1. **Binaries:** Linux `rex` CLI/server binary (`/usr/local/bin/rex`), `openssh-server` (configured for key-only auth via forwarded or workspace-scoped public key), `git`, `tmux`/`jq`/`ripgrep`, and Python 3.11+.
2. **Pre-Configured `pi` Environment:**
* `@mariozechner/pi-coding-agent` installed globally.
* `~/.pi/agent/settings.json` pre-populated with `defaultProvider` and `defaultModel` so any `pi` instance launched via `rex send` boots directly into its ready prompt without blocking on interactive model selection.
* `rex skill setup` executed during image build so `~/.pi/skills/` and Rex lifecycle status hooks are active out of the box.


3. **Orchestrator Skill (`~/.pi/skills/rex-orchestrator/SKILL.md`):** Instructs the lead `pi` instance on Tier-1 vs. Tier-2 dispatch rules, file-based artifact handoffs (avoiding prose summaries), and mandatory `rex run --wait` verification gates.

### 4.2 Host CLI Specification (`cli`)

The host `cli` wraps `sbx` and `rex` client commands behind a predictable subcommand interface. State (port allocations, sandbox names, workspace paths) is persisted in a lightweight local registry (`~/.config/rexctl/workspaces.json`).

#### Subcommand Contract

| Command | Behavior & Implementation Details |
| --- | --- |
| `cli up <path> [--name <ws>] [--tailscale]` | 1. Resolves canonical `<path>` and derives `<ws>` (defaulting to directory basename).<br>

<br>2. Allocates a deterministic unused loopback port (`2222–2299`) in `workspaces.json`.<br>

<br>3. Launches `sbx run --name rex-<ws> --publish 127.0.0.1:<port>:22 --template sbx-rex-pi <path>`.<br>

<br>4. Bootstraps `rex server start` inside the sandbox (adding `--tailscale --tailscale-hostname=rex-<ws>` when requested).<br>

<br>5. Registers `ssh://agent@127.0.0.1:<port>` in the local Rex host list. |
| `cli attach <ws> [--gui | --tty]` | Opens the native macOS Rex window attached to `rex-<ws>` (`rex -S ssh://agent@127.0.0.1:<port>`), or attaches in the current terminal. |
| `cli ls` | Queries `workspaces.json` joined with live `sbx ls` status, displaying workspace name, host path, local SSH port, Tailscale URL, and container state. |
| `cli exec <ws> -- <cmd...>` | Executes an administrative or pre-flight command inside `rex-<ws>` via `sbx exec` without opening a GUI pane. |
| `cli down <ws> [--rm]` | Gracefully stops the sandboxed Rex server and stops (or removes with `--rm`) the `sbx` container, freeing the mapped port in `workspaces.json`. |

### 4.3 Dual-Tier Subagent Execution Model

Inside an attached Rex session, the lead `pi` orchestrator selects between two execution tiers based on task statefulness and supervision requirements:

```text
                        ┌──────────────────────────┐
                        │  Lead Orchestrator (Pi)  │
                        │    (Rex Pane 1)          │
                        └────────────┬─────────────┘
                                     │
                 ┌───────────────────┴───────────────────┐
                 ▼                                       ▼
   ┌───────────────────────────┐           ┌───────────────────────────┐
   │ Tier 1: In-Process / -p   │           │ Tier 2: Rex Split Pane    │
   │ • Ephemeral, read-only    │           │ • Stateful, long-running  │
   │ • Code search, schema     │           │ • Cross-agent (Codex/CC)  │
   │   validation, triage      │           │ • Live TUIs / REPLs       │
   │ • Zero pane clutter       │           │ • Mobile/Desktop takeover │
   └───────────────────────────┘           └───────────────────────────┘

```

1. **Tier 1 (Ephemeral Headless Subagents):**
* **Mechanism:** Pi native subagent extension or `pi -p` executed as a bounded child call.
* **Use Case:** Read-only repository reconnaissance, log filtering, or quick structured transformations completing in under 60 seconds.
* **Benefit:** Avoids terminal pane proliferation and returns structured JSON directly into the orchestrator's context.


2. **Tier 2 (Rex Pane-Backed Workers):**
* **Mechanism:** `rex split` + `rex send` (or `pi-rex-subagents` bridge) spawning an interactive `pi`, `claude`, `codex`, or stateful REPL (`psql`, `lldb`, dev server) in a dedicated PTY block.
* **Use Case:** Multi-file implementation in isolated Git worktrees, long-running batch jobs, heterogeneous agent code review, or interactive debugging.
* **Benefit:** Full visual observability, live tab status notifications (`working` / `waiting` / `idle`), survival across client disconnects, and direct human keyboard intervention from macOS or iOS/iPadOS.



### 4.4 Inter-Agent Coordination & Verification Gates

To prevent context degradation ("telephone game" summaries) and race conditions:

* **Artifact-Based Handoffs:** Agents exchange state via structured files on the shared workspace filesystem (e.g., `.agent-bus/plan.md`, `.agent-bus/review.json`, or `git diff`) rather than long injected prompt strings.
* **File Ownership / Git Worktrees:** Concurrent write workers operate either on disjoint directory scopes or isolated Git worktrees (`git worktree add`) before merging.
* **Deterministic Verification Gates:** The orchestrator never relies on a worker's self-reported completion. Every delegation stage concludes with a blocking deterministic gate (`rex run --wait -- <test_or_lint_command>`) that inspects the actual process exit code (`0` required) and caps automated retry loops at 3 iterations before flagging the pane for human intervention.

---

## 5. Security & Threat Model

| Threat Vector | Mitigation in Design |
| --- | --- |
| **Prompt Injection / Rogue Shell Command on Host** | Neither the Rex daemon nor any `pi` process runs on macOS. Host filesystem outside `<HOST_WORKSPACE_PATH>` is unmounted and unreachable from `sbx`. |
| **Sandbox Escape via Host Rex Socket** | Host `REX_SERVER` socket is never mounted or bridged into `sbx`. The Rex server runs strictly inside the container's own namespace. |
| **Unauthorized Remote Access to Sandboxed Rex** | Loopback SSH binds exclusively to `127.0.0.1:<port>` (never `0.0.0.0`) with key-based authentication; mobile access traverses encrypted WireGuard tunnels via authenticated Tailscale tailnet ACLs. |
| **Source Data Corruption by Workers** | Critical read-only inputs can be permission-locked (`chmod -R a-w`) on the host prior to `cli up` or mounted read-only, restricting writes to output/working paths. |
| **Runaway Token Burn / Infinite Agent Loops** | `rex run --wait` enforces deterministic exit gates and explicit iteration caps (max 3 retries), transitioning the pane to `waiting` for human review on repeated failure. |

---

## 6. Operational Considerations & Edge Cases

* **Subagent TUI Readiness Race Condition:** When spawning an interactive Tier-2 `pi` pane via `rex split` + `rex send`, sending task input before the TUI initializes drops characters. Mitigate by either (a) pre-configuring `defaultProvider`/`defaultModel` in the image and waiting for the prompt readiness signal via `rex block call program-status`, or (b) launching bounded workers via `rex run --wait -- pi -p "<prompt>"` when interactive steering is not needed.
* **Port Collisions Across Restarts:** `cli` validates port availability (`lsof -iTCP:<port>`) before `sbx run` and reconciles stale entries in `~/.config/rexctl/workspaces.json` against `sbx ls` on every invocation.
* **Container Lifecycle vs. Session Persistence:** Closing the macOS Rex app or disconnecting iOS leaves `rex-<ws>` and all running panes intact inside `sbx`. Only `cli down <ws>` terminates the sandboxed daemon.

---

## 7. Implementation Plan

### Phase 1: Base Image & Pi Wiring

* Author the `sbx-rex-pi` template Dockerfile installing Linux `rex`, `openssh-server`, `pi`, default model configuration (`~/.pi/agent/settings.json`), and running `rex skill setup`.
* Author `~/.pi/skills/rex-orchestrator/SKILL.md` defining Tier-1/Tier-2 routing and `rex run --wait` verification rules.

### Phase 2: Host CLI (`cli` / `rexctl`)

* Implement `cli` (in Python or Go) managing `~/.config/rexctl/workspaces.json`, port allocation (`2222–2299`), `up`, `attach`, `ls`, `exec`, and `down` commands.
* Add optional `--tailscale` flag integration to invoke `rex server start --tailscale --tailscale-hostname=rex-<ws>` and output the MagicDNS pairing URL.

### Phase 3: End-to-End Validation

* Provision two isolated workspaces (`cli up ~/ws-alpha` and `cli up ~/ws-beta --tailscale`).
* Verify host isolation (confirm zero `rex` or `pi` server processes on macOS, confirm inability to read `~/.ssh` from inside either sandbox).
* Execute a 3-pane workflow (Lead Pi + Tier-2 Worker Pane + `rex run --wait` test gate) and verify simultaneous attachment from both Rex for Mac and Rex for iPhone/iPad.
