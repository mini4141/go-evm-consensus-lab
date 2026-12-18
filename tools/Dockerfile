# Contract toolchain: Foundry (forge, cast, anvil; forge-managed solc 0.8.39), Halmos and Slither.
# Used by scripts/ so nothing is installed on the host.
FROM python:3.12-slim-trixie
ARG FOUNDRY_VERSION=v1.11.0
ARG SOLC_VERSION=0.8.39
RUN apt-get update && apt-get install -y --no-install-recommends git curl ca-certificates jq \
 && rm -rf /var/lib/apt/lists/*
RUN curl -fsSL "https://github.com/foundry-rs/foundry/releases/download/${FOUNDRY_VERSION}/foundry_${FOUNDRY_VERSION}_linux_amd64.tar.gz" \
    | tar -xz -C /usr/local/bin forge cast anvil
RUN pip install --no-cache-dir halmos==0.3.3 slither-analyzer==0.11.6
# Pre-fetch solc for forge (svm) so builds run offline.
RUN mkdir -p /tmp/warm/src && cd /tmp/warm \
 && printf '[profile.default]\nsolc_version = "%s"\n' "${SOLC_VERSION}" > foundry.toml \
 && printf '// SPDX-License-Identifier: MIT\npragma solidity 0.8.39;\ncontract W {}\n' > src/W.sol \
 && forge build >/dev/null && rm -rf /tmp/warm
RUN git config --global --add safe.directory '*'
WORKDIR /work
