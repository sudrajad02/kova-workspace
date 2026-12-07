FROM node:22-bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
    bash \
    ca-certificates \
    curl \
    git \
    golang \
    python3 \
    python3-pip \
    && rm -rf /var/lib/apt/lists/*

# Install supported coding agent CLIs globally inside the sandbox image.
RUN npm install -g @openai/codex @anthropic-ai/claude-code opencode-ai

# Non-root execution user with writable /workspace directory.
RUN useradd -m -u 10001 -s /bin/bash agent \
    && mkdir -p /workspace \
    && chown -R agent:agent /workspace

USER agent
WORKDIR /workspace

CMD ["sleep", "infinity"]
