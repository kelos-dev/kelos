FROM ubuntu:26.04

ARG GO_VERSION=1.27.4

RUN apt-get update && apt-get install -y \
    make \
    curl \
    ca-certificates \
    git \
    tini \
    sudo \
    && curl -fsSL https://deb.nodesource.com/setup_22.x | bash - \
    && apt-get install -y nodejs \
    && curl -fsSL https://cli.github.com/packages/githubcli-archive-keyring.gpg \
       -o /usr/share/keyrings/githubcli-archive-keyring.gpg \
    && echo "deb [arch=$(dpkg --print-architecture) signed-by=/usr/share/keyrings/githubcli-archive-keyring.gpg] https://cli.github.com/packages stable main" \
       > /etc/apt/sources.list.d/github-cli.list \
    && apt-get update \
    && apt-get install -y gh \
    && rm -rf /var/lib/apt/lists/*

RUN ARCH=$(dpkg --print-architecture) \
    && TARBALL="go${GO_VERSION}.linux-${ARCH}.tar.gz" \
    && curl -fsSL -o "/tmp/${TARBALL}" "https://dl.google.com/go/${TARBALL}" \
    && curl -fsSL -o "/tmp/${TARBALL}.sha256" "https://dl.google.com/go/${TARBALL}.sha256" \
    && echo "$(cat /tmp/${TARBALL}.sha256)  /tmp/${TARBALL}" | sha256sum -c - \
    && tar -C /usr/local -xzf "/tmp/${TARBALL}" \
    && rm "/tmp/${TARBALL}" "/tmp/${TARBALL}.sha256"

ENV PATH="/usr/local/go/bin:${PATH}"

COPY cursor/kelos_entrypoint.sh /kelos_entrypoint.sh
RUN chmod +x /kelos_entrypoint.sh

COPY hack/agent-gh-wrapper.sh /usr/local/bin/gh
RUN chmod +x /usr/local/bin/gh

ARG TARGETARCH
COPY bin/kelos-capture-linux-${TARGETARCH} /kelos/kelos-capture
COPY bin/kelos-results-linux-${TARGETARCH} /usr/local/bin/kelos-results

RUN useradd -u 61100 -m -s /bin/bash agent \
    && echo 'agent ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/agent \
    && chmod 0440 /etc/sudoers.d/agent \
    && visudo -cf /etc/sudoers.d/agent
RUN mkdir -p /home/agent/.cursor /home/agent/.local/bin && chown -R agent:agent /home/agent

USER agent
RUN test "$(id -u)" = 61100 \
    && test "$(sudo -n id -u)" = 0

ARG CURSOR_CLI_VERSION=2026.12.15-99da7c2
RUN ARCH=$(uname -m) \
    && case "$ARCH" in x86_64) ARCH="x64" ;; aarch64) ARCH="arm64" ;; esac \
    && INSTALL_DIR="$HOME/.local/share/cursor-agent/versions/${CURSOR_CLI_VERSION}" \
    && mkdir -p "$INSTALL_DIR" "$HOME/.local/bin" \
    && curl -fsSL "https://downloads.cursor.com/lab/${CURSOR_CLI_VERSION}/linux/${ARCH}/agent-cli-package.tar.gz" \
       | tar --strip-components=1 -xz -C "$INSTALL_DIR" \
    && ln -sf "$INSTALL_DIR/cursor-agent" "$HOME/.local/bin/agent" \
    && ln -sf "$INSTALL_DIR/cursor-agent" "$HOME/.local/bin/cursor-agent"

ENV GOPATH="/home/agent/go"
ENV PATH="/home/agent/.local/bin:${GOPATH}/bin:${PATH}"

WORKDIR /workspace

ENTRYPOINT ["/usr/bin/tini", "-g", "--", "agent"]
