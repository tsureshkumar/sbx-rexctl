# Project Constitution: `rex-orch-cli`

**Parent Spec:** [spec.md](./spec.md)  
**Scope:** Non-negotiable architectural principles, security boundaries, and engineering standards governing all features and milestones.

---

## 1. Core Architectural Invariants

1. **Zero Host Agent Execution:** Neither `rex server` nor any `pi` (or Tier-2 worker) process may ever execute directly on the macOS host. All agent runtimes, shells, and Rex daemons MUST run inside workspace-scoped `sbx` microVMs.
2. **Thin-Client Presentation Only:** macOS, iPhone, and iPad Rex apps act strictly as thin GUI/terminal clients attaching over loopback SSH (`127.0.0.1:<port>`) or authenticated Tailscale MagicDNS. Closing a client MUST leave the `sbx` microVM and its Rex panes running.
3. **MicroVM Isolation (`sbx`), Not Shared-Kernel Containers:** Each workspace runs in its own `sbx` microVM booted from the `sbx-rex-pi` template image, mounted **exclusively** to the canonical `<HOST_WORKSPACE_PATH>`.
4. **No Host Socket Bridging:** Host `REX_SERVER` sockets, `~/.ssh`, cloud credentials (`~/.aws`, `~/.config/gcloud`, etc.), and other workspaces MUST NEVER be mounted or bridged into an `sbx` microVM.
5. **Single-Port Host-LLM Bridging Only:** When `--host-llm` is enabled, `rexctl` may forward **only** the single specified loopback LLM port into the microVM via a scoped SSH reverse tunnel (`127.0.0.1:<port> -> 127.0.0.1:<port>`), and MUST terminate that tunnel on `rexctl down`.

---

## 2. Security & Access Control Principles

1. **Loopback-Only SSH:** Host port forwarding for sandbox SSH MUST bind exclusively to `127.0.0.1:<port>` (range `2222–2299`), never `0.0.0.0`.
2. **Workspace-Scoped Key-Only Auth:** `sshd` inside `sbx-rex-pi` MUST disable password, keyboard-interactive, and root login. `rexctl` MUST generate per-workspace Ed25519 keypairs (`~/.config/rexctl/keys/`) rather than reusing the operator's personal `~/.ssh/id_*` keys.
3. **Encrypted Mobile Access:** Remote mobile attachment MUST traverse encrypted WireGuard tunnels via authenticated Tailscale tailnet ACLs (`--tailscale --tailscale-hostname=rex-<ws>`).
4. **Read-Only Input Protection:** Critical source inputs may be permission-locked on the host or mounted read-only; workers must not mutate paths outside their declared ownership or worktree.

---

## 3. Multi-Agent & Verification Discipline

1. **Dual-Tier Execution:**
   * **Tier 1 (In-Process / `pi -p`):** Ephemeral, read-only reconnaissance or `< 60s` transforms—zero pane clutter.
   * **Tier 2 (Rex Split Pane):** Stateful, long-running, cross-harness (`pi`, `claude`, `codex`, REPLs), or human-supervisable work.
2. **Artifact-First Handoffs:** Agents exchange plans, task scopes, and reports via structured files under `.agent-bus/`, not long prose prompts.
3. **Disjoint Ownership / Git Worktrees:** Concurrent write workers MUST operate on disjoint directory globs or isolated `git worktree` branches.
4. **Deterministic Verification Gates:** Completion is NEVER self-reported by an LLM. Every stage MUST pass a blocking `rex run --wait -- <cmd>` exit-code-0 check, with a hard cap of **3** automated retries before transitioning to `waiting` for human intervention.

---

## 4. Go CLI (`rexctl`) Engineering Standards

1. **Explicit Subprocess Boundaries:** All `sbx` and `rex` CLI invocations MUST sit behind Go interfaces (`sbx.Runner`, `rexclient.Client`) so business logic is 100% unit-testable without Docker/`sbx` on CI.
2. **Atomic State Persistence:** `~/.config/rexctl/workspaces.json` MUST be written atomically (temp file + `os.Rename`, mode `0600`) and reconciled against live `sbx ls` on every state-mutating or listing command.
3. **Predictable Exit Codes:** `0` (success), `1` (runtime/`sbx`/`rex` error), `2` (invalid args/conflict), `3` (workspace not found/stopped), `4` (port pool exhausted).
