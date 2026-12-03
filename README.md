# QR Code API Server — v2.5.0-hardened

A production-oriented HTTP service written in Go that converts structured information into QR codes. The API is versioned at `/api/v1`, supports optional API-key protection, and returns PNG QR codes directly in JSON as both Base64 and a data URI.

## Features

- URL QR codes
- vCard contact QR codes
- Wi-Fi configuration QR codes (WPA, WEP, and open networks)
- iCalendar event QR codes
- Plain text QR codes
- Small-file payload QR codes for embeddable data URIs
- Number QR codes
- Email, SMS, and geolocation QR codes as useful additional types, including browser-based location shortcuts and a map preview
- Optional custom PNG logos or a server-configured fallback logo at the QR center
- Optional custom PNG website logo in the header and browser tab
- Batch generation requires an explicit Generate QR code action and does not create preview requests while editing batch inputs
- Security-hardened API key handling, trusted proxy configuration, bounded resource processing, immutable container dependencies, and hardened runtime isolation
- API-key protection for `/api/v1/*` via `X-API-Key` or `Authorization: Bearer`, with configurable key entry in the hosted website
- Configurable fixed-window rate limiting with independent limits for every IP address
- JSON validation, structured errors, request logging, security headers, and graceful shutdown
- Kubernetes Deployment, Service, ConfigMap, and Secret example
- Scratch-based, non-root container with no shell or package manager
- Public OpenAPI 3.1 specification at `/openapi.yaml`
- Sleek interactive QR-code web studio hosted alongside the API at `/` and publicly available at [Big QR Studio](https://qr-studio.bigvault.cloud/)
- Embeddable QR-code generator for cross-origin iframe integrations at `/` or `/embed`
- Clickable, keyboard-accessible QR previews that copy PNG images to the clipboard
- Responsive QR type navigation that keeps available types visible and moves overflow types into a compact menu

## Quick start

### Local Go

```bash
export API_KEY="$(openssl rand -base64 32)"
go run ./cmd/server
```

Open the hosted web interface locally:

```text
http://localhost:8080/
```

The deployed [Big QR Studio](https://qr-studio.bigvault.cloud/) uses the new public URL.

Enter the configured API key in the web interface, choose a QR type, and generate or download it.

Embed the full interactive generator on another website:

```html
<iframe
  src="https://qr-studio.bigvault.cloud/embed"
  title="QR code generator"
  width="100%"
  height="720"
  style="border: 0"
  allow="clipboard-write"
></iframe>
```

The `/embed` route uses a compact layout for framed pages. Adding `?embed=1` to `/` provides the same layout if you prefer to keep the site's root URL.

Call the health endpoint:

```bash
curl http://localhost:8080/healthz
```

Create a URL QR code:

```bash
curl --fail --request POST http://localhost:8080/api/v1/qr/url \
  --header 'Content-Type: application/json' \
  --header "X-API-Key: ${API_KEY}" \
  --data '{"url":"https://example.com","size":256,"recovery":"medium"}' \
  | jq -r '.qr_code.data_uri' \
  | sed 's/^data:image\/png;base64,//' \
  | base64 --decode > qr.png
```

### Docker

```bash
docker pull ghcr.io/faolanbig/qr-code-api-server:v2.5.0-hardened
docker run --rm --name qr-code-api \
  --publish 8080:8080 \
  --env API_KEY="$(openssl rand -base64 32)" \
  ghcr.io/faolanbig/qr-code-api-server:v2.5.0-hardened

curl --fail http://localhost:8080/healthz
```

To use a separate website header and browser-tab logo:

```bash
docker run --rm --name qr-code-api \
  --publish 8080:8080 \
  --env API_KEY="$(openssl rand -base64 32)" \
  --env WEBSITE_LOGO_PATH="/app/custom-logo.png" \
  --mount type=bind,source="$(pwd)/custom-logo.png",target=/app/custom-logo.png,readonly \
  ghcr.io/faolanbig/qr-code-api-server:v2.5.0-hardened
```

### Docker Compose

Copy `.env.example` to `.env`, replace the placeholder API key, and start the service:

```bash
cp .env.example .env
# Edit .env and set API_KEY to the output of: openssl rand -base64 32
docker compose pull
docker compose up -d
docker compose ps
curl --fail http://127.0.0.1:8080/healthz
```

Stop and remove the service with:

```bash
docker compose down
```

The Compose configuration runs a versioned image read-only with dropped capabilities and resource limits. The runtime uses a minimal scratch image, while the build stage uses the pinned Go 1.27.4 Alpine image; the container runs as a non-root numeric user and exposes health endpoints to the orchestrator.

## API overview

The bare `/api/v1/*` API always requires a valid API key. `API_KEY_ENABLED=true` makes the hosted web interface collect an API key and call `/api/v1/*`; `API_KEY_ENABLED=false` hides the key field and lets the website use a server-side website route, while `/api/v1/*` remains protected. `API_KEY` is always required and must contain at least 32 characters and must not be a known placeholder or low-entropy value. Public application endpoints include `/`, `/embed`, `/healthz`, `/readyz`, and `/openapi.yaml`; `/openapi.yaml` contains the complete machine-readable API specification.

```text
POST /api/v1/qr/url
POST /api/v1/qr/vcard
POST /api/v1/qr/wifi
POST /api/v1/qr/calendar
POST /api/v1/qr/text
POST /api/v1/qr/file
POST /api/v1/qr/number
POST /api/v1/qr/email
POST /api/v1/qr/sms
POST /api/v1/qr/geolocation
GET  /api/v1/
```

All generation endpoints accept `size` (128–2048 pixels) and `recovery` (`low`, `medium`, `high`, or `highest`). The defaults are `256` and `medium`. They also accept `show_logo` and `logo_png_base64`; alternatively, callers may use `multipart/form-data` and upload the PNG as `logo` or `logo_file`. Logos are rendered in a small clear zone and automatically use the `highest` recovery level for reliable scanning.

## Workato

The SDK-format connector is available at [`workato/connector.rb`](workato/connector.rb). Import it as a custom connector, configure the API base URL and API key, and use it to call the health/readiness, OpenAPI, API index, and all ten QR-generation endpoints.

When `show_logo=true` and no custom PNG is supplied, the server uses `FALLBACK_LOGO_PATH`. Invalid custom PNGs return `400 Bad Request`; logo rendering never silently falls back to an unrelated image.

Successful responses contain the generated PNG inside the JSON response:

```json
{
  "qr_code": {
    "type": "url",
    "format": "png",
    "size": 256,
    "recovery": "highest",
    "logo_included": true,
    "logo_source": "fallback",
    "png_base64": "iVBORw0KGgo...",
    "data_uri": "data:image/png;base64,iVBORw0KGgo..."
  }
}
```

For complete request and response documentation, see [API documentation](docs/api.md) or retrieve the machine-readable [OpenAPI specification](docs/openapi.yaml) through `/openapi.yaml`. Stable release notes are available in [docs/releases/v2.5.0-hardened.md](docs/releases/v2.5.0-hardened.md). A detailed stable-release security review is available in [SECURITY-REVIEW_v2.5.0-hardened.md](reports/security/SECURITY-REVIEW_v2.5.0-hardened.md). Historical release-candidate documents remain in [docs/releases/v2.5.0-hardened-rc.md](docs/releases/v2.5.0-hardened-rc.md) and [SECURITY-REVIEW_v2.5.0-hardened-rc.md](reports/security/SECURITY-REVIEW_v2.5.0-hardened-rc.md).

## Configuration

| Variable | Required | Default | Description |
|---|---:|---|---|
| `API_KEY_ENABLED` | No | `true` | Set to `false` to hide the key field and enable keyless website mode; does not disable `/api/v1` authentication |
| `API_KEY` | Yes | none | Cryptographically random API key; at least 32 characters |
| `TRUSTED_PROXY_CIDRS` | No | none | Comma-separated proxy CIDRs allowed to supply `X-Real-IP` or `X-Forwarded-For`; all-address trust is rejected |
| `LISTEN_ADDRESS` | No | `:8080` | HTTP listen address; port-only values such as `8080` or `80` are accepted |
| `READ_TIMEOUT` | No | `10s` | HTTP read timeout |
| `WRITE_TIMEOUT` | No | `10s` | HTTP write timeout |
| `IDLE_TIMEOUT` | No | `60s` | HTTP keep-alive timeout |
| `SHUTDOWN_TIMEOUT` | No | `15s` | Graceful shutdown timeout |
| `RATE_LIMIT_ENABLED` | No | `true` | Enable the per-IP general rate limit |
| `RATE_LIMIT_REQUESTS` | No | `60` | Maximum requests allowed per IP during each rate-limit window |
| `RATE_LIMIT_WINDOW` | No | `1m` | Fixed rate-limit window duration |
| `FALLBACK_LOGO_PATH` | No | `assets/fallback-logo.png` | PNG used when `show_logo=true` has no custom logo |
| `WEBSITE_LOGO_PATH` | No | none | Optional separate PNG shown in the website header and browser tab; must be a valid PNG |
| `LOGO_MAX_BYTES` | No | `1048576` | Maximum custom or fallback PNG size |
| `BATCH_MAX_ITEMS` | No | `100` | Maximum number of QR codes generated in one batch request |
| `OPENAPI_PATH` | No | `docs/openapi.yaml` | OpenAPI specification file served at `/openapi.yaml` |
| `COPYRIGHT_ENABLED` | No | `true` | Set to `false` to hide the copyright footer |
| `COPYRIGHT_TEXT` | No | `2026 Carl Öttinger` | Text displayed after the copyright symbol in the footer |

Copy `.env.example` when preparing local environment configuration. `.env` is not loaded automatically; export the variables or use your process manager/container platform.

> **Copyright notice:** The copyright notice must not be changed to another person's or organization's name without permission from me, Carl Öttinger, the copyright holder of this repository.

## Kubernetes

Create a Secret first rather than deploying the checked-in placeholder value:

```bash
kubectl -n default create secret generic qr-code-api \
  --from-literal=api-key="$(openssl rand -base64 32)"

kubectl apply -f deploy/kubernetes/configmap.yaml
kubectl apply -f deploy/kubernetes/deployment.yaml
kubectl apply -f deploy/kubernetes/service.yaml
```

Or build and deploy the image, then use Kustomize:

```bash
docker pull ghcr.io/faolanbig/qr-code-api-server:v2.5.0-hardened
kubectl apply -k deploy/kubernetes
```

Before production use, keep the API key in a Secret or secret manager, configure image registry credentials if needed, and use an ingress or gateway with TLS. See [deployment documentation](docs/deployment.md).

## Development

```bash
go mod download
go fmt ./...
go test ./...
go vet ./...
go build ./...
```

Tests cover payload formatting, PNG generation, authentication, validation, and HTTP responses.

## Project structure

```text
cmd/server/                 Application entry point
internal/config/            Environment configuration
internal/httpserver/        HTTP routing, middleware, handlers
internal/qrcode/            Payload builders and PNG rendering
internal/httpserver/web/    Embedded interactive web interface
assets/                     Default and fallback image assets
deploy/kubernetes/          Kubernetes manifests and Kustomize entry point
docs/                       API, deployment, OpenAPI, and release documentation
docs/releases/              Historical release notes
tests/                      Additional HTTP and integration test assets
workato/                    Workato SDK-format connector
compose.yaml                Hardened Docker Compose deployment
reports/security/           Security review reports
Dockerfile                  Multi-stage, non-root container image
LICENSE                     MIT license
```

## Security

- Never commit real API keys or production Secrets.
- Use a secret manager or Kubernetes Secret in production.
- Terminate TLS at an ingress, gateway, or load balancer.
- Restrict network access to trusted clients.
- Rotate keys if they are disclosed.
- The server intentionally has no persistent storage and does not log request bodies or API keys.

## Limitations

- File QR codes encode a data URI directly. They are suitable for small files only; the API rejects files larger than 1024 decoded bytes.
- QR payloads are limited by QR-code capacity. The selected library enforces its own maximum.
- No built-in horizontal scaling state is required; generation is stateless.
- Custom logos must be PNG images with dimensions between 16×16 and 1024×1024 pixels.
- The configured fallback logo is loaded at startup and must be a valid PNG.
- When `WEBSITE_LOGO_PATH` is set, it must point to a valid PNG with dimensions between 16×16 and 1024×1024 pixels.
