#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
IMAGE_TAG="${IMAGE_TAG:-sbx-rex-pi:latest}"
PLATFORM="${PLATFORM:-linux/arm64}"
BASE_IMAGE="${BASE_IMAGE:-ubuntu:24.04}"
PI_DEFAULT_PROVIDER="${PI_DEFAULT_PROVIDER:-anthropic}"
PI_DEFAULT_MODEL="${PI_DEFAULT_MODEL:-claude-sonnet-4-20250514}"
REX_BIN_URL="${REX_BIN_URL:-}"
REQUIRE_REX="${REQUIRE_REX:-1}"

echo "==> Building ${IMAGE_TAG} (${PLATFORM}) from ${BASE_IMAGE}"
docker build \
  --platform "${PLATFORM}" \
  --build-arg "BASE_IMAGE=${BASE_IMAGE}" \
  --build-arg "PI_DEFAULT_PROVIDER=${PI_DEFAULT_PROVIDER}" \
  --build-arg "PI_DEFAULT_MODEL=${PI_DEFAULT_MODEL}" \
  --build-arg "REX_BIN_URL=${REX_BIN_URL}" \
  --build-arg "REQUIRE_REX=${REQUIRE_REX}" \
  -t "${IMAGE_TAG}" \
  "${SCRIPT_DIR}"

echo "==> Verifying ${IMAGE_TAG}"
docker run --rm --entrypoint /bin/bash "${IMAGE_TAG}" -c '
  set -euo pipefail
  sshd -t
  pi --version
  jq -e ".defaultProvider and .defaultModel" /home/agent/.pi/agent/settings.json >/dev/null
  su - agent -c "test -r /home/agent/.pi/skills/rex-orchestrator/SKILL.md"
  if [ "'"${REQUIRE_REX}"'" = "1" ]; then
    command -v rex >/dev/null
    rex --help >/dev/null
  fi
  echo "ALL CHECKS PASSED"
'
