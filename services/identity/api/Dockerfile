# Stage 1: Build identity and shared platform/go
FROM golang:1.26.12-alpine AS builder
ENV GOWORK=off GOTOOLCHAIN=local CGO_ENABLED=0 GOOS=linux
WORKDIR /src

COPY platform/go/go.mod platform/go/go.sum* ./platform/go/
COPY services/identity/api/go.mod services/identity/api/go.sum* ./services/identity/api/

RUN --mount=type=cache,target=/go/pkg/mod \
    cd platform/go && go mod download
RUN --mount=type=cache,target=/go/pkg/mod \
    cd services/identity/api && go mod download

COPY platform/go/ ./platform/go/
COPY services/identity/api/ ./services/identity/api/

WORKDIR /src/services/identity/api
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /out/seed ./cmd/seed
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /out/partnercli ./cmd/partner-company

# Stage 2: Minimal runtime image
FROM alpine:3.22 AS runtime
RUN adduser -D -g '' app
WORKDIR /app
COPY --from=builder --chown=app:app /out/ ./
COPY --from=builder --chown=app:app /src/services/identity/api/migrations ./migrations
USER app
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null|| exit 1
CMD ["./server"]
