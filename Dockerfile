# Multi-stage build for EasyPlan (Konzept.md, section 8).
#
# Build stage: Go 1.27.5, static binary without CGO. The minimum version
# is declared in go.mod; this image may move to newer patch releases of the
# same minor version (1.27.5 -> 1.27.6) through Dependabot, because the build
# stays valid with the newer patch version. A minor bump (1.27 -> 1.28)
# changes the go directive in go.mod and is done manually in a commit that
# changes go.mod and this Dockerfile together.
# Runtime stage: Wolfi (chainguard/static), without shell and without root.
# The image is rebuilt continuously, so its packages stay free of known
# vulnerabilities. It is only offered as "latest", the digest pins it. Only /data is
# written, everything else stays read-only.
#
# Both base images are pinned to a digest. Dependabot keeps tag and digest in
# sync for the "docker" ecosystem, so the pin stays verifiable over time.

# --- Build stage -------------------------------------------------------------
FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS build

WORKDIR /src

# Dependencies first, so this layer stays in the cache when the code changes.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Static binary: no CGO, no paths from the build machine, no debug symbols.
# The build stage always runs on the platform of the builder and Go compiles
# for the target platform, so an image for arm64 needs no emulation.
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w" -o /out/easyplan ./cmd/easyplan

# Create the data directory and hand it over to the runtime user. The
# runtime stage has no shell, so this happens here.
RUN mkdir -p /out/data && chown 65532:65532 /out/data

# --- Runtime stage -----------------------------------------------------------
FROM cgr.dev/chainguard/static:latest@sha256:9616212efb30553fb3426d2ce6dc82ff0c0199b209052683a76401331b654b80

COPY --from=build /out/easyplan /easyplan
# /data belongs to the nonroot user, so that a named volume is writable.
COPY --from=build --chown=65532:65532 /out/data /data

ENV EASYPLAN_ADDR=:8080 \
    EASYPLAN_DATA=/data \
    TZ=Europe/Zurich

USER 65532:65532

VOLUME /data
EXPOSE 8080

# The healthcheck calls the subcommand of the binary itself: no shell, no curl.
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/easyplan", "healthcheck"]

ENTRYPOINT ["/easyplan"]
