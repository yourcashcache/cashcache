# Stage 1: Build Svelte 5 PWA frontend (npm workspaces)
FROM --platform=$BUILDPLATFORM node:24-slim AS web-builder
WORKDIR /src

COPY package.json package-lock.json ./
COPY packages/core/ ./packages/core/
COPY web/package.json ./web/package.json
RUN npm ci --workspace=@cashcache/core --workspace=cashcache-web

COPY web/ ./web/
RUN npm run build --workspace=cashcache-web

# Stage 2: Build static pure-Go binary (CGO_ENABLED=0 via modernc.org/sqlite)
FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS go-builder
WORKDIR /src

ARG TARGETOS=linux
ARG TARGETARCH

COPY go.mod go.sum* ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY migrations/ ./migrations/
COPY web/embed.go ./web/embed.go
COPY --from=web-builder /src/web/dist ./web/dist

RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /out/cashcache ./cmd/server \
    && mkdir -p /out/data \
    && chown 65532:65532 /out/data

# Stage 3: Minimal distroless runtime (nonroot UID/GID 65532, bundled CA certs)
FROM gcr.io/distroless/static-debian12:nonroot

LABEL org.opencontainers.image.source="https://github.com/yourcashcache/cashcache" \
      org.opencontainers.image.description="Self-hosted personal finance platform" \
      org.opencontainers.image.licenses="AGPL-3.0-only"

COPY --from=go-builder /out/cashcache /cashcache
COPY --from=go-builder --chown=65532:65532 /out/data /data

ENV DATA_DIR=/data \
    PORT=8080 \
    APP_ENV=production

USER nonroot:nonroot
EXPOSE 8080
VOLUME ["/data"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 CMD ["/cashcache", "-healthcheck"]

ENTRYPOINT ["/cashcache"]
