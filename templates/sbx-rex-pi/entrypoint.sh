#!/usr/bin/env bash
set -euo pipefail

mkdir -p /run/sshd
chmod 0755 /run/sshd

if [ ! -f /etc/ssh/ssh_host_ed25519_key ]; then
  ssh-keygen -A
fi

# Start sshd in background if not already running
if ! pgrep -x sshd >/dev/null 2>&1; then
  /usr/sbin/sshd
fi

exec "$@"
