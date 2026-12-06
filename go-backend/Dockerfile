# syntax=docker/dockerfile:1
ARG GO_IMAGE=golang:1.22-alpine
ARG RUNTIME_IMAGE=alpine:latest

FROM ${GO_IMAGE} AS builder
ARG GOPROXY=https://goproxy.cn,direct
ENV GOPROXY=${GOPROXY} \
    CGO_ENABLED=0 \
    GOOS=linux

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/graphinsight-api ./cmd/api

FROM ${RUNTIME_IMAGE} AS runtime
RUN sed -i 's/dl-cdn.alpinelinux.org/mirrors.aliyun.com/g' /etc/apk/repositories 2>/dev/null || true && \
    apk add --no-cache ca-certificates tzdata || true && \
    addgroup -S graphinsight && adduser -S -G graphinsight graphinsight && \
    mkdir -p /app/media /app/documents && \
    chown -R graphinsight:graphinsight /app

WORKDIR /app
COPY --from=builder /out/graphinsight-api /app/graphinsight-api

ENV API_HOST=0.0.0.0 \
    API_PORT=8081 \
    MEDIA_STORAGE_PATH=/app/media \
    DOCUMENT_STORAGE_PATH=/app/documents \
    GIN_MODE=release

VOLUME ["/app/media", "/app/documents"]
EXPOSE 8081

USER graphinsight
HEALTHCHECK --interval=15s --timeout=5s --start-period=10s --retries=5 \
    CMD wget -qO- http://127.0.0.1:8081/health >/dev/null 2>&1 || exit 1

ENTRYPOINT ["/app/graphinsight-api"]
