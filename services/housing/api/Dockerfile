
FROM golang:1.26.12-alpine AS builder

ENV GOWORK=off \
    GOTOOLCHAIN=local \
    CGO_ENABLED=0 \
    GOOS=linux

WORKDIR /src

COPY services/housing/api/go.* ./services/housing/api/
COPY platform/go/go.* ./platform/go/

RUN --mount=type=cache,target=/go/pkg/mod \
    cd platform/go && go mod download
RUN --mount=type=cache,target=/go/pkg/mod \
    cd services/housing/api && go mod download

COPY platform/go ./platform/go
COPY services/housing/api/ ./services/housing/api/

WORKDIR /src/services/housing/api

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate/main.go
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /out/seed ./cmd/seed/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /out/seed-assignments ./cmd/seed-assignments/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /out/scheduler ./cmd/scheduler/


FROM alpine:3.22 AS runtime

RUN adduser -D -g '' app

WORKDIR /app

COPY --from=builder --chown=app:app /out/ ./

COPY --from=builder --chown=app:app \
    /src/services/housing/api/migrations ./migrations

USER app

EXPOSE 8080

CMD ["./server"]
