ARG BASE_IMAGE=ubuntu:24.04
FROM ${BASE_IMAGE}

ARG DEBIAN_FRONTEND=noninteractive
ARG NODE_MAJOR=22
ARG PI_DEFAULT_PROVIDER=anthropic
ARG PI_DEFAULT_MODEL=claude-sonnet-4-20250514
ARG REX_BIN_URL=""
ARG REQUIRE_REX=1

# Core system tools & openssh-server
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    curl \
    git \
    gnupg \
    jq \
    openssh-server \
    python3 \
    python3-venv \
    ripgrep \
    sudo \
    tmux \
  && rm -rf /var/lib/apt/lists/*

# Node.js LTS + @mariozechner/pi-coding-agent
RUN curl -fsSL "https://deb.nodesource.com/setup_${NODE_MAJOR}.x" | bash - \
  && apt-get install -y --no-install-recommends nodejs \
  && rm -rf /var/lib/apt/lists/* \
  && npm install -g @mariozechner/pi-coding-agent \
  && npm cache clean --force

# Ensure non-root operator user `agent` exists
RUN id -u agent >/dev/null 2>&1 || useradd -m -s /bin/bash agent \
  && mkdir -p /home/agent/.ssh /home/agent/.pi/agent /home/agent/.pi/skills/rex-orchestrator /run/sshd \
  && chmod 0700 /home/agent/.ssh \
  && chown -R agent:agent /home/agent

# Rex installation (explicit REX_BIN_URL, pre-installed in base image, or official apt repo)
RUN if [ -n "${REX_BIN_URL}" ]; then \
      curl -fsSL "${REX_BIN_URL}" -o /usr/local/bin/rex && chmod 0755 /usr/local/bin/rex; \
    elif ! command -v rex >/dev/null 2>&1; then \
      curl -fsSL https://pkgs.superlogical.com/rex/install.sh | sh; \
    fi \
  && if [ "${REQUIRE_REX}" = "1" ] && ! command -v rex >/dev/null 2>&1; then \
      echo "ERROR: rex binary not found after installation." >&2; \
      exit 1; \
    fi

# Hardened SSH config (key-only auth for user `agent`, no static keys baked)
COPY 99-rexctl.conf /etc/ssh/sshd_config.d/99-rexctl.conf
RUN sshd -t \
  && printf 'agent ALL=(ALL) NOPASSWD: ALL\n' > /etc/sudoers.d/agent \
  && chmod 0440 /etc/sudoers.d/agent

# Pre-configured Pi settings & rex-orchestrator skill
RUN jq -n --arg p "${PI_DEFAULT_PROVIDER}" --arg m "${PI_DEFAULT_MODEL}" \
    '{defaultProvider: $p, defaultModel: $m}' > /home/agent/.pi/agent/settings.json \
  && chown agent:agent /home/agent/.pi/agent/settings.json

COPY --chown=agent:agent skills/rex-orchestrator/SKILL.md /home/agent/.pi/skills/rex-orchestrator/SKILL.md

# Wire Rex lifecycle hooks & skills if rex binary is present
RUN if command -v rex >/dev/null 2>&1; then \
      su - agent -c "rex skill setup"; \
    fi

COPY entrypoint.sh /usr/local/bin/rexctl-entrypoint.sh
RUN chmod 0755 /usr/local/bin/rexctl-entrypoint.sh

WORKDIR /home/agent
ENTRYPOINT ["/usr/local/bin/rexctl-entrypoint.sh"]
CMD ["sleep", "infinity"]
