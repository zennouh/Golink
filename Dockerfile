# Build stage
FROM golang:1.26-alpine AS builder

WORKDIR /app

# Download dependencies first to reuse Docker layer cache.
COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY pkg/ ./pkg/

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/golink ./cmd/server

# Runtime stage
FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S appgroup \
    && adduser -S appuser -G appgroup

WORKDIR /app

COPY --from=builder /out/golink /app/golink
COPY --chown=appuser:appgroup migrations/ /app/migrations/

USER appuser

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
    CMD wget -qO- http://127.0.0.1:${APP_PORT:-8080}/health >/dev/null || exit 1

ENTRYPOINT ["/app/golink"]
