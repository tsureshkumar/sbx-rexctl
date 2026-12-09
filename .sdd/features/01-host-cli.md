# Feature 01: Host Control-Plane CLI (`rexctl`)

**Constitution:** [constitution.md](../constitution.md) | **Roadmap:** [Phase 2](../roadmap.md#phase-2-host-cli-rexctl-in-go)  
**Target Binary:** `rexctl` (Go, `~/.local/bin/rexctl`)  
**Module Path:** `github.com/tsureshkumar/incubate/rex-orch-cli`

---

## 1. Overview

`rexctl` is the macOS host CLI that provisions, inspects, attaches to, executes administrative commands in, and tears down workspace-scoped `sbx` microVMs running `rex server` and `pi`.

---

## 2. State Registry (`~/.config/rexctl/workspaces.json`)

Mode `0600` (directory `0700`), written atomically (temp file + `os.Rename`).

```json
{
  "version": 1,
  "workspaces": {
    "ws-alpha": {
      "name": "ws-alpha",
      "sandbox_name": "rex-ws-alpha",
      "host_path": "/Users/alice/projects/ws-alpha",
      "ssh_port": 2222,
      "ssh_user": "agent",
      "ssh_key_path": "/Users/alice/.config/rexctl/keys/ws-alpha_ed25519",
      "tailscale_enabled": true,
      "tailscale_hostname": "rex-ws-alpha",
      "tailscale_url": "https://rex-ws-alpha.tailnet.ts.net",
      "host_llm_endpoint": "http://127.0.0.1:11434/v1",
      "host_llm_model": "llama3.2",
      "host_llm_tunnel_pid": 41234,
      "template": "sbx-rex-pi",
      "created_at": "2026-12-09T09:00:00Z",
      "updated_at": "2026-12-09T09:05:00Z"
    }
  }
}
```

### Port Pool & SSH Keys
* **Port Pool:** `2222–2299` on `127.0.0.1` (78 concurrent workspaces max). Reconcile `workspaces.json` against `sbx ls` and verify loopback availability (`net.Listen` / `lsof`) before assigning.
* **Workspace SSH Keys:** Generate per-workspace Ed25519 keypair under `~/.config/rexctl/keys/<ws>_ed25519` (`0600`) and `.pub` (`0644`); inject public key into `/home/agent/.ssh/authorized_keys` (`0600`) inside the microVM during `up`.

---

## 3. Subcommand Contract

Global flags: `--config <path>`, `--json`, `--verbose` (`-v`).

| Subcommand | Behavior |
| --- | --- |
| `rexctl up <path> [--name <ws>] [--tailscale] [--template <image>] [--host-llm <port\|url>] [--host-llm-model <id>]` | Canonicalize `<path>` (reject `/` or `$HOME`); derive/validate `<ws>` (`^[a-z0-9][a-z0-9-]{0,31}$`); reconcile `sbx ls` (idempotent if same path, exit `2` if path conflict, or if orphan `rex-<ws>` exists in `sbx`); allocate port `2222–2299` and keypair; run `sbx run --detach --name rex-<ws> --publish 127.0.0.1:<port>:22 --template <template> shell <path>`; inject pubkey & start `sshd`; if `--host-llm` is set, start a single-port SSH reverse tunnel (for localhost/port) and write `/home/agent/.pi/agent/models.json` + `settings.json`; run `rex server start` (with `--tailscale --tailscale-hostname=rex-<ws>` if requested); register `ssh://agent@127.0.0.1:<port>` in local Rex; persist `workspaces.json`. |
| `rexctl attach <ws> [--gui \| --tty]` | Mutually exclusive `--gui` (default) / `--tty`. Verify `rex-<ws>` is running (else exit `3`); launch macOS Rex GUI or `rex -S ssh://agent@127.0.0.1:<port>`. |
| `rexctl ls` | Join `workspaces.json` with live `sbx ls` by `rex-<ws>`; flag `running`, `stopped`, `missing`, `orphan`; render table or `--json`. |
| `rexctl exec <ws> -- <cmd...>` | Verify `rex-<ws>` is running; execute `sbx exec` streaming stdio and propagating remote exit code. |
| `rexctl down <ws> [--rm]` | Terminate any active `--host-llm` SSH tunnel PID; best-effort `sbx exec rex-<ws> -- rex server stop` (10s timeout); `sbx stop rex-<ws>`; if `--rm`, remove microVM, `rex hosts remove <ws>`, delete entry from `workspaces.json` (freeing port), and remove workspace keypair. |

---

## 4. Go Package Layout & Exit Codes

```text
rex-orch-cli/
├── cmd/rexctl/main.go
└── internal/
    ├── cli/         # Subcommands & flag parsing
    ├── config/      # workspaces.json load/save & atomic writes
    ├── ports/       # 2222–2299 allocation & loopback check
    ├── sshkeys/     # Ed25519 keygen & microVM authorized_keys injection
    ├── sbx/         # sbx.Runner interface + exec impl
    └── rexclient/   # rexclient.Client interface + host registration/attach
```

**Exit Codes:** `0` success, `1` runtime error, `2` invalid args/conflict, `3` workspace not found/stopped, `4` port pool exhausted.
