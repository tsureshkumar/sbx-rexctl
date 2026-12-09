# Feature 03: Orchestrator Skill & Coordination (`rex-orchestrator`)

**Constitution:** [constitution.md](../constitution.md) | **Roadmap:** [Phase 1](../roadmap.md#phase-1-microvm-base-template--pi-wiring) & [Phase 3](../roadmap.md#phase-3-end-to-end-validation)  
**Skill Path (inside `sbx-rex-pi`):** `/home/agent/.pi/skills/rex-orchestrator/SKILL.md`

---

## 1. Dual-Tier Execution Routing

| Criterion | Tier 1: In-Process / `pi -p` | Tier 2: Rex Split Pane (`rex split`) |
| --- | --- | --- |
| **Mutability** | Read-only (search, triage, schema check, log filter) or tiny pure transform | Multi-file writes, refactoring, builds, stateful sessions |
| **Duration** | `< 60s` | `>= 60s`, batch jobs, dev servers |
| **Harness** | `pi` native subagent / `pi -p` | `pi`, `claude`, `codex`, `psql`, `lldb`, interactive REPLs |
| **Supervision** | None needed; return JSON/summary | Live TUI, tab status badges, Mac/iOS keyboard takeover |

---

## 2. Tier-2 Spawn & TUI Readiness Protocol

1. **Bounded Non-Interactive Worker (no live steering needed):**
   ```bash
   rex split --direction right --name <worker-name>
   rex run --pane <worker-name> --wait -- pi -p "<prompt_pointing_to_.agent-bus/tasks/<worker>.md>"
   ```
2. **Interactive TUI Worker (human takeover / multi-turn steering):**
   ```bash
   rex split --direction right --name <worker-name>
   rex send --pane <worker-name> "pi" Enter
   rex block call program-status --pane <worker-name>
   ```
   Orchestrator MUST wait for the ready signal from `rex block call program-status` before sending task input via `rex send`.

---

## 3. Artifact Handoffs (`.agent-bus/`) & Worktrees

| Path | Producer | Consumer | Purpose |
| --- | --- | --- | --- |
| `.agent-bus/plan.md` | Lead Pi | Workers | Task breakdown, file ownership, acceptance criteria |
| `.agent-bus/tasks/<worker>.md` | Lead Pi | Specific Worker | Scoped worker task spec |
| `.agent-bus/reports/<worker>.json` | Worker | Lead Pi | Structured report (`status`, `files_changed`, `tests_run`, `notes`) |
| `.agent-bus/review.json` | Reviewer | Lead Pi | Cross-agent review findings |

Parallel write workers MUST own disjoint file globs or run in isolated `git worktree add .worktrees/<worker> -b agent/<worker>` directories.

---

## 4. Deterministic Verification Gates (`rex run --wait`)

1. Every delegation stage concludes with `rex run --wait -- <test_or_lint_command>` in a verification pane (Pane 3) or target worktree.
2. `exit_code == 0`: Proceed to merge / next stage.
3. `exit_code != 0`: Write output to `.agent-bus/gate-failure.log` and re-dispatch fix task, capped at **3** automated retries. On the 3rd failure, transition to `waiting` for human intervention.
