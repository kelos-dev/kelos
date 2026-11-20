# Derived from the official Kelos claude-code image (pin to the version your cluster runs).
# Adds the .NET SDK + ICU so agents can build/test .NET without a per-run download.
# No Go toolchain needed to build this: it only layers on top of the published image.
ARG KELOS_VERSION=v0.64.0
FROM ghcr.io/kelos-dev/claude-code:${KELOS_VERSION}

ARG DOTNET_VERSION=10.0.404
USER root
# ICU (the base image has none; without it dotnet aborts in GlobalizationMode) + dotnet runtime deps
RUN apt-get update \
    && ICU="$(apt-cache search --names-only '^libicu[0-9]+$' | awk '{print $1}' | sort -V | tail -1)" \
    && echo "Installing $ICU" \
    && apt-get install -y --no-install-recommends "$ICU" libssl3t64 zlib1g libstdc++6 \
    && rm -rf /var/lib/apt/lists/*
RUN curl -fsSL https://dot.net/v1/dotnet-install.sh -o /tmp/dotnet-install.sh \
    && bash /tmp/dotnet-install.sh --version "${DOTNET_VERSION}" --install-dir /usr/share/dotnet \
    && ln -s /usr/share/dotnet/dotnet /usr/local/bin/dotnet \
    && rm /tmp/dotnet-install.sh
ENV DOTNET_ROOT=/usr/share/dotnet \
    DOTNET_CLI_TELEMETRY_OPTOUT=1 \
    DOTNET_NOLOGO=1
USER claude
