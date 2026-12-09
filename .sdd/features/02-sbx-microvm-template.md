# Feature 02: `sbx` MicroVM Template (`sbx-rex-pi`)

**Constitution:** [constitution.md](../constitution.md) | **Roadmap:** [Phase 1](../roadmap.md#phase-1-microvm-base-template--pi-wiring)  
**Template Name:** `sbx-rex-pi` (`linux/arm64`)

---

## 1. Purpose

`sbx-rex-pi` is a custom Docker Sandbox (`sbx`) template image used to boot an isolated **microVM** via `sbx run --template sbx-rex-pi <path>` (not a shared-kernel Docker container). Baking all binaries, hardened SSH config, Pi defaults, and skills into the template eliminates cold-start setup and prevents interactive TUI hangs when spawning Tier-2 `pi` panes.

---

## 2. User & Installed Toolchain

* **Operator User:** `agent` (`/home/agent`), working directory mounted to `<HOST_WORKSPACE_PATH>`.
* **System Packages:** `openssh-server`, `git`, `jq`, `ripgrep` (`rg`), `tmux`, `curl`, `ca-certificates`, `python3` (3.11+), `python3-venv`, Node.js LTS (20+/22+) + `npm`.
* **Rex:** Linux `arm64` binary at `/usr/local/bin/rex` (`0755`).
* **Pi:** `@mariozechner/pi-coding-agent` installed globally via `npm`.

---

## 3. Hardened SSH Server (`/etc/ssh/sshd_config.d/99-rexctl.conf`)

* `Port 22`, `ListenAddress 0.0.0.0` (exposed on host **only** via `--publish 127.0.0.1:<port>:22`)
* `PermitRootLogin no`
* `PasswordAuthentication no`
* `KbdInteractiveAuthentication no`
* `PubkeyAuthentication yes`
* `AllowUsers agent`
* `AllowAgentForwarding no`, `X11Forwarding no`
* `/home/agent/.ssh` pre-created (`0700`, `agent:agent`); **no static keys baked into image** (per-workspace keys injected at `rexctl up`).

---

## 4. Pre-Configured Pi & Rex Wiring

1. **`/home/agent/.pi/agent/settings.json`:** Pre-populated with `defaultProvider` and `defaultModel` (parameterized via build `ARG`s `PI_DEFAULT_PROVIDER` / `PI_DEFAULT_MODEL`) so `pi` boots directly to its ready prompt without blocking on interactive model selection. When `rexctl up --host-llm` is used, `rexctl` updates `settings.json` and writes `/home/agent/.pi/agent/models.json` with a `host-llm` OpenAI-compatible provider pointing to the forwarded endpoint.
2. **Rex Lifecycle Hooks:** `rex skill setup` executed as `agent` during image build so `~/.pi/skills/` and Rex pane status hooks (`working` / `waiting` / `idle`) are active on microVM boot.
3. **Orchestrator Skill:** `/home/agent/.pi/skills/rex-orchestrator/SKILL.md` baked in (see [03-orchestrator-skill.md](./03-orchestrator-skill.md)).

---

## 5. Acceptance Checks

* `linux/arm64` template build succeeds cleanly.
* `rex --version`, `pi --version`, and `sshd -t` pass inside the image.
* `settings.json` is valid JSON; `SKILL.md` is readable by `agent`.
* Password SSH login is rejected; key-based login as `agent` succeeds once `authorized_keys` is populated.
