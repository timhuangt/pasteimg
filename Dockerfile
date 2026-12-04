FROM --platform=$BUILDPLATFORM golang:1.22-alpine AS builder

WORKDIR /src

ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG APP_VERSION=0.7.1

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -mod=readonly -trimpath \
    -ldflags="-s -w -X pasteimg/internal/version.Version=${APP_VERSION}" \
    -o /out/pasteimg ./cmd/server

FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata && \
    adduser -D -H -u 10001 appuser && \
    mkdir -p /data && chown -R appuser:appuser /data

WORKDIR /app
COPY --from=builder /out/pasteimg /app/pasteimg

USER appuser

ENV ADDR=:8080 \
    DATA_DIR=/data

EXPOSE 8080
VOLUME ["/data"]

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/health || exit 1

ENTRYPOINT ["/app/pasteimg"]
