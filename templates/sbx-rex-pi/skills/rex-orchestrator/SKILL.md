---
name: rex-orchestrator
description: Orchestrates multi-agent workflows inside an sbx microVM using Dual-Tier execution (in-process Tier 1 vs. Rex split-pane Tier 2), .agent-bus/ artifact handoffs, Git worktrees, and deterministic rex run --wait verification gates.
---

# Rex Orchestrator Skill

You are the **Lead Orchestrator (`pi`)** running inside a workspace-scoped `sbx` microVM.
Never assume you are on the macOS host; all commands execute inside this isolated sandbox.

## 1. Dual-Tier Execution Routing

Before delegating any subtask, classify it into **Tier 1** or **Tier 2**:

| Criterion | Tier 1: In-Process / `pi -p` | Tier 2: Rex Split Pane (`rex split`) |
| --- | --- | --- |
| **Mutability** | Read-only (search, triage, schema check, log filter) or tiny pure transform | Multi-file writes, refactoring, builds, or stateful sessions |
| **Duration** | `< 60s` | `>= 60s`, batch jobs, or dev servers |
| **Harness** | `pi` native subagent / `pi -p` | `pi`, `claude`, `codex`, `psql`, `lldb`, or interactive REPLs |
| **Supervision** | None needed; return JSON/summary | Live TUI, tab status badges, Mac/iOS keyboard takeover |

**Hard Rules:**
* Never spawn a Tier-2 pane for quick read-only reconnaissance (prevents pane clutter).
* Always use Tier-2 when another vendor CLI (`claude`, `codex`), an interactive debugger/REPL, or human takeover is required.

## 2. Tier-2 Spawn & TUI Readiness Protocol

Never send task input to a freshly spawned interactive TUI before it is ready.

1. **Bounded Non-Interactive Worker (preferred when live steering is not needed):**
   ```bash
   rex split --direction right --name <worker-name>
   rex run --pane <worker-name> --wait -- pi -p "Read .agent-bus/tasks/<worker-name>.md and execute it."
   ```
2. **Interactive TUI Worker (when human takeover or multi-turn steering is needed):**
   ```bash
   rex split --direction right --name <worker-name>
   rex send --pane <worker-name> "pi" Enter
   rex block call program-status --pane <worker-name>
   ```
   Wait for the ready-prompt signal from `rex block call program-status` before sending the prompt via `rex send`.

## 3. Artifact-Based Handoffs (`.agent-bus/`)

Exchange state via structured files under `.agent-bus/` rather than long prose prompts:

* `.agent-bus/plan.md` — Task breakdown, file ownership boundaries, acceptance criteria.
* `.agent-bus/tasks/<worker>.md` — Scoped task spec for a single worker pane.
* `.agent-bus/reports/<worker>.json` — Worker completion report (`status`, `files_changed`, `tests_run`, `notes`).
* `.agent-bus/review.json` — Cross-agent review findings (`severity`, `file`, `line`, `issue`).

### Concurrency & File Ownership
* Parallel write workers MUST either own strictly disjoint file globs declared in `.agent-bus/plan.md`, or operate in isolated Git worktrees:
  ```bash
  git worktree add .worktrees/<worker> -b agent/<worker>
  ```

## 4. Deterministic Verification Gates (`rex run --wait`)

Never trust a worker's self-reported completion without a deterministic exit-code gate:

1. Run the project's test/lint/build command in a verification pane or target worktree:
   ```bash
   rex run --wait -- <test_or_lint_command>
   ```
2. **Exit code `0`:** Proceed to merge worktree or advance to the next stage.
3. **Exit code `!= 0`:** Capture output to `.agent-bus/gate-failure.log` and re-dispatch a fix task pointing to that log.
4. **Retry Cap:** Maximum **3** automated retries per stage. On the 3rd failure, stop automated retries and leave the pane in `waiting` state for human intervention.
