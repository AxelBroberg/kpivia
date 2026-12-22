# syntax=docker/dockerfile:1

# Kpivia container image: a static, non-root, distroless image with the web UI
# embedded in the server binary.
#
#   docker build -t kpivia:dev .                  (or: make docker)
#   docker buildx build --platform linux/amd64,linux/arm64 .
#
# The builder stages run on the build host's platform and cross-compile, so
# multi-arch builds need no emulation.
#
# Health checks: the runtime image has no shell or curl, so it declares no
# HEALTHCHECK. Probe the server over HTTP from outside instead: GET /healthz
# (liveness) and GET /readyz (readiness), e.g. Kubernetes httpGet probes or a
# load balancer health check. See docs/operations/install.md.

# Base images are pinned by digest; Renovate keeps tags and digests current.
ARG GO_IMAGE=golang:1.26.12-trixie@sha256:d4ca7b1da911392371dfaa6475e733b7a6426da36ab8d28ccc7b0899c8191cf9
ARG NODE_IMAGE=node:26.15.0-trixie-slim@sha256:a1d9d671994fc2d26e297ac56b4b1522a8bc7fa71c43b14cd1b1fe6c5116f7dc

# cgo switch. 1 (the default) links the embedded DuckDB engine against glibc
# and runs on distroless/cc (glibc, libgcc, libstdc++). 0 builds a fully
# static binary on distroless/static without DuckDB support. Both runtimes
# are Debian 13, like the builder.
ARG CGO_ENABLED=1

# DuckDB version of the embedded engine (the go-duckdb bindings in go.mod).
# internal/extract/store has a test that fails when this drifts, so bump both
# together. The httpfs extension (OpenSSL crypto for encrypted extracts,
# ADR-0010) is bundled into the image: nothing is downloaded at runtime.
ARG DUCKDB_VERSION=v2.0.1

# ---------------------------------------------------------------------------
# Web UI
# ---------------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM ${NODE_IMAGE} AS web
WORKDIR /src/web
# Install the pnpm version pinned by "packageManager" in package.json
# (Node.js 25+ no longer bundles Corepack).
COPY web/package.json ./
RUN pm="$(node -p 'require("./package.json").packageManager.split("+")[0]')" \
 && npm install --global --no-fund --no-audit "$pm"
COPY web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN --mount=type=cache,id=pnpm-store,target=/root/.local/share/pnpm/store \
    pnpm install --frozen-lockfile
COPY web/ ./
# Node's default heap limit is derived from the machine's RAM and is too small for
# the Vite build on a 2 GB server (the public demo); this raises it. Override with
# --build-arg WEB_BUILD_HEAP_MB=... where more or less is wanted.
ARG WEB_BUILD_HEAP_MB=1536
RUN NODE_OPTIONS="--max-old-space-size=${WEB_BUILD_HEAP_MB}" pnpm build

# ---------------------------------------------------------------------------
# DuckDB extensions (httpfs), fetched once at build time for the target
# platform and version. DuckDB verifies the extension signature when loading
# (unsigned extensions stay disabled), and the checksum is printed in the
# build log for provenance. Without cgo there is no DuckDB and the directory
# stays empty.
# ---------------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM ${GO_IMAGE} AS duckdb-ext
ARG TARGETARCH
ARG CGO_ENABLED
ARG DUCKDB_VERSION
RUN set -eu; mkdir -p /ext; \
    if [ "$CGO_ENABLED" = 1 ]; then \
      case "$TARGETARCH" in amd64) platform=linux_amd64 ;; arm64) platform=linux_arm64 ;; \
        *) echo "unsupported target $TARGETARCH" >&2; exit 1 ;; esac; \
      dir="/ext/$DUCKDB_VERSION/$platform"; mkdir -p "$dir"; \
      curl --fail --silent --show-error --location --retry 3 \
        "https://extensions.duckdb.org/$DUCKDB_VERSION/$platform/httpfs.duckdb_extension.gz" \
        | gunzip > "$dir/httpfs.duckdb_extension"; \
      test -s "$dir/httpfs.duckdb_extension"; \
      sha256sum "$dir/httpfs.duckdb_extension"; \
    fi

# ---------------------------------------------------------------------------
# Go server
# ---------------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM ${GO_IMAGE} AS build
ARG TARGETOS TARGETARCH BUILDARCH
ARG CGO_ENABLED
# Cross C toolchain, only needed for cgo builds for a foreign architecture.
RUN if [ "$CGO_ENABLED" = 1 ] && [ "$TARGETARCH" != "$BUILDARCH" ]; then \
      case "$TARGETARCH" in \
        amd64) triple=x86-64-linux-gnu; dpkgarch=amd64 ;; \
        arm64) triple=aarch64-linux-gnu; dpkgarch=arm64 ;; \
        *) echo "unsupported cgo target $TARGETARCH" >&2; exit 1 ;; \
      esac; \
      apt-get update \
      && apt-get install -y --no-install-recommends "gcc-$triple" "g++-$triple" "libc6-dev-$dpkgarch-cross" \
      && rm -rf /var/lib/apt/lists/*; \
    fi
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
ARG VERSION=dev
ARG REVISION=""
ARG CREATED=""
# Extra Go build tags. BUILD_TAGS=community builds the pure AGPL-3.0-only
# Community edition without the commercially licensed ee/ code (ADR-0039).
ARG BUILD_TAGS=""
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    if [ "$CGO_ENABLED" = 1 ] && [ "$TARGETARCH" != "$BUILDARCH" ]; then \
      case "$TARGETARCH" in amd64) export CC=x86_64-linux-gnu-gcc CXX=x86_64-linux-gnu-g++ ;; \
                            arm64) export CC=aarch64-linux-gnu-gcc CXX=aarch64-linux-gnu-g++ ;; esac; \
    fi; \
    pkg=github.com/AxelBroberg/kpivia/internal/platform/buildinfo; \
    CGO_ENABLED="$CGO_ENABLED" GOOS="$TARGETOS" GOARCH="$TARGETARCH" \
    go build -trimpath -tags "embedui $BUILD_TAGS" -buildvcs=false \
      -ldflags "-s -w -X $pkg.version=$VERSION -X $pkg.commit=$REVISION -X $pkg.buildTime=$CREATED" \
      -o /out/kpivia ./cmd/kpivia
# Becomes /var/lib/kpivia in the runtime image (which has no shell).
RUN mkdir /out/data

# ---------------------------------------------------------------------------
# Runtime
# ---------------------------------------------------------------------------
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS runtime-cgo0
FROM gcr.io/distroless/cc-debian13:nonroot@sha256:147226966a55b5d45e282d5c504872f2b0abcc2ef2a3a7eba44f8e175f872bdd AS runtime-cgo1

FROM runtime-cgo${CGO_ENABLED}
ARG VERSION=dev
ARG REVISION=""
ARG CREATED=""
LABEL org.opencontainers.image.title="Kpivia" \
      org.opencontainers.image.description="Self-hosted business intelligence platform" \
      org.opencontainers.image.url="https://github.com/AxelBroberg/kpivia" \
      org.opencontainers.image.source="https://github.com/AxelBroberg/kpivia" \
      org.opencontainers.image.documentation="https://github.com/AxelBroberg/kpivia/blob/main/docs/operations/install.md" \
      org.opencontainers.image.vendor="Kpivia" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}" \
      org.opencontainers.image.created="${CREATED}"
COPY --from=build /out/kpivia /usr/local/bin/kpivia
# For KPIVIA_DATA_DIR: owned by the server's user, so that a new named volume
# mounted here is writable.
COPY --from=build --chown=65532:65532 /out/data /var/lib/kpivia
COPY --from=duckdb-ext /ext /usr/local/lib/kpivia/duckdb-extensions
ENV KPIVIA_EXTRACTS_EXTENSION_DIR=/usr/local/lib/kpivia/duckdb-extensions
# Listen on all interfaces inside the container (the binary's default is loopback).
ENV KPIVIA_HTTP_ADDR=:8080
EXPOSE 8080
# 65532:65532 is the distroless "nonroot" user; numeric so that Kubernetes
# runAsNonRoot can verify it.
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/kpivia"]
CMD ["serve"]
