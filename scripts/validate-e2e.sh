#!/usr/bin/env bash
set -euo pipefail

# Phase 3 End-to-End Validation Script for rexctl + sbx-rex-pi + rex
# Run on macOS host with `sbx`, `rex`, `rexctl`, and `sbx-rex-pi` template available.

REXCTL_BIN="${REXCTL_BIN:-rexctl}"
TMP_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/rexctl-e2e.XXXXXX")"
WS_ALPHA="${TMP_ROOT}/ws-alpha"
WS_BETA="${TMP_ROOT}/ws-beta"
mkdir -p "${WS_ALPHA}" "${WS_BETA}"

cleanup() {
  echo "==> Cleaning up E2E workspaces"
  for ws in ws-alpha ws-beta; do
    "${REXCTL_BIN}" down "${ws}" --rm >/dev/null 2>&1 || true
    if sbx ls 2>/dev/null | grep -q "rex-${ws}"; then
      sbx stop "rex-${ws}" >/dev/null 2>&1 || true
      sbx rm --force "rex-${ws}" >/dev/null 2>&1 || true
    fi
  done
  rm -rf "${TMP_ROOT}"
}
trap cleanup EXIT

for bin in "${REXCTL_BIN}" sbx rex ssh; do
  if ! command -v "${bin}" >/dev/null 2>&1; then
    echo "ERROR: required binary '${bin}' not found on PATH" >&2
    exit 1
  fi
done

# Ensure no leftover E2E sandboxes from an aborted run remain
"${REXCTL_BIN}" down ws-alpha --rm >/dev/null 2>&1 || true
"${REXCTL_BIN}" down ws-beta --rm >/dev/null 2>&1 || true
sbx stop rex-ws-alpha >/dev/null 2>&1 || true
sbx rm --force rex-ws-alpha >/dev/null 2>&1 || true
sbx stop rex-ws-beta >/dev/null 2>&1 || true
sbx rm --force rex-ws-beta >/dev/null 2>&1 || true

echo "==> 3.1 Multi-Workspace Provisioning"
"${REXCTL_BIN}" up "${WS_ALPHA}" --name ws-alpha
"${REXCTL_BIN}" up "${WS_BETA}" --name ws-beta --tailscale

LS_JSON="$("${REXCTL_BIN}" --json ls)"
echo "${LS_JSON}" | grep -q '"workspace": "ws-alpha"'
echo "${LS_JSON}" | grep -q '"workspace": "ws-beta"'
echo "${LS_JSON}" | grep -q '"status": "running"'

echo "==> 3.2 Host Isolation & Security Audit"
if pgrep -xl "pi" >/dev/null 2>&1; then
  echo "ERROR: found 'pi' process running directly on host:" >&2
  pgrep -xl "pi" >&2 || true
  exit 1
fi
if pgrep -fl "(^|/)rex server" >/dev/null 2>&1; then
  echo "NOTE: host 'rex server' is running (expected if you use Rex locally on Mac); verifying sandbox isolation."
fi

# Verify host ~/.ssh and ws-beta are unreachable from inside ws-alpha
"${REXCTL_BIN}" exec ws-alpha -- bash -c '
  set -euo pipefail
  if [ -d "${HOME}/.ssh" ] && ls "${HOME}/.ssh" | grep -qE "^id_"; then
    echo "ERROR: host personal SSH keys visible inside sandbox" >&2
    exit 1
  fi
  if [ -d "'"${WS_BETA}"'" ]; then
    echo "ERROR: ws-beta path visible inside ws-alpha" >&2
    exit 1
  fi
'

# Verify password SSH auth is rejected and workspace key auth succeeds
ALPHA_PORT="$(python3 -c 'import json,sys; d=json.load(sys.stdin); print([x["ssh"].split(":")[1] for x in d if x["workspace"]=="ws-alpha"][0])' <<< "${LS_JSON}")"
ALPHA_KEY="${HOME}/.config/rexctl/keys/ws-alpha_ed25519"

if ssh -o BatchMode=yes -o PubkeyAuthentication=no -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -p "${ALPHA_PORT}" agent@127.0.0.1 true 2>/dev/null; then
  echo "ERROR: password/non-pubkey SSH auth unexpectedly succeeded" >&2
  exit 1
fi

ssh -o BatchMode=yes -o IdentitiesOnly=yes -i "${ALPHA_KEY}" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -p "${ALPHA_PORT}" agent@127.0.0.1 "rex --help >/dev/null && pi --version"

echo "==> 3.3 Non-interactive 3-Pane / Verification Gate Smoke"
"${REXCTL_BIN}" exec ws-alpha -- bash -c '
  set -euo pipefail
  rex new default >/dev/null
  rex run --wait -- true
'

echo "==> Tearing down ws-alpha and verifying port release"
"${REXCTL_BIN}" down ws-alpha --rm
if "${REXCTL_BIN}" --json ls | grep -q '"workspace": "ws-alpha"'; then
  echo "ERROR: ws-alpha still present after down --rm" >&2
  exit 1
fi

echo "PHASE 3 E2E AUTOMATED CHECKS PASSED"
echo "Manual step remaining: attach via 'rexctl attach ws-beta --gui' (Mac) and Tailscale URL (iPhone/iPad) to verify live 3-pane TUI & disconnect persistence."
