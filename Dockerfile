FROM golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS build

WORKDIR /src
COPY go.mod go.sum ./
COPY vendor ./vendor
COPY cmd ./cmd
COPY internal ./internal
COPY assets ./assets
COPY docs/openapi.yaml ./docs/openapi.yaml
RUN CGO_ENABLED=0 GOTOOLCHAIN=local go build -mod=vendor -trimpath -ldflags="-s -w" -o /out/qrcode-api ./cmd/server

FROM scratch

LABEL org.opencontainers.image.title="QR Code API Server" \
      org.opencontainers.image.version="v2.5.0-hardened" \
      org.opencontainers.image.source="https://github.com/FaolanBig/qr-code_api_server"

WORKDIR /app
COPY --from=build --chown=65532:65532 /out/qrcode-api /app/qrcode-api
COPY --from=build --chown=65532:65532 /src/assets /app/assets
COPY --from=build --chown=65532:65532 /src/docs/openapi.yaml /app/docs/openapi.yaml

USER 65532:65532
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
  CMD ["/app/qrcode-api", "--healthcheck"]

ENTRYPOINT ["/app/qrcode-api"]
