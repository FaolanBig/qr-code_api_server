# Local Test Report: QR Code API Server v2.5.0-hardened

**Test date:** 2026-12-03

**Target release:** `v2.5.0-hardened`

**Reviewed branch:** `release_version_v2.5.0-hardened`

**Reviewed HEAD:** `b3b86236cbfa123d6460c7a1e6385bb7d96dcfd5`

**RC baseline:** `v2.5.0-hardened-rc` at `0193450489412c4b51145f245550057cc1f2b118`

**Docker:** Docker 29.10.1

**Host:** Linux

**Local stable-identity image:** `qr-code-api-server:v2.5.0-hardened-local`

**Local stable-identity image manifest:** `sha256:22603ecc7525115466d4bc507d98dd388c79e665b6d4a5838b43e197eb305d27`

## Executive Summary

The post-RC stable source passed the complete Go test suite, race tests, static analysis, build, dependency vulnerability scan, Workato connector tests, Docker Compose validation, Kubernetes manifest validation, and a local stable-identity container smoke test.

The source changes from the RC baseline retain the hardened authentication, proxy, resource-boundary, browser, container, dependency, and Calendar-range controls. The stable-specific fixes add exact release-tag publication validation, stable release identity, Kubernetes writable `/tmp` storage, and a corrected Workato API-key hint.

No application or test failure was found in the reviewed stable source or local stable-identity image.

## Source Validation

| Check | Result |
|---|---|
| `go test ./...` | Pass |
| `go test -race ./...` | Pass |
| `go vet ./...` | Pass |
| `go build ./...` | Pass |
| `govulncheck ./...` | Pass; no vulnerabilities found |
| `ruby workato/test_connector.rb` | Pass; 3 runs, 12 assertions |
| Docker Compose configuration with a generated API key | Pass |
| `kubeconform -strict -summary deploy/kubernetes/configmap.yaml deploy/kubernetes/deployment.yaml deploy/kubernetes/service.yaml` | Pass; 3 resources valid |
| `git diff --check` | Pass |

## Docker Build

The final stable-identity Dockerfile was built locally:

```bash
docker build -t qr-code-api-server:v2.5.0-hardened-local .
```

The build produced a 15.8 MiB scratch-runtime image and reported OCI metadata:

- Title: `QR Code API Server`
- Version: `v2.5.0-hardened`
- Source: `https://github.com/FaolanBig/qr-code_api_server`
- Runtime user: `65532:65532`

This local image is not the GHCR stable artifact and was not signed or published.

## Container Smoke Test

The stable-identity image was started with:

- Read-only root filesystem
- 16 MiB `/tmp` tmpfs
- Numeric user `65532:65532`
- Linux capabilities dropped
- `no-new-privileges`
- 256 MiB memory limit
- 1 CPU limit
- 256-process PID limit

| Test | Result |
|---|---|
| Container starts | Pass |
| `/healthz` returns `200` | Pass |
| `/readyz` returns `200` | Pass |
| Container healthcheck binary passes | Pass |
| API index with configured key returns `200` | Pass |
| API index identifies `v2.5.0-hardened` | Pass |
| Missing API key returns `401` | Pass |
| Wrong API key returns `401` | Pass |
| CSP header is present | Pass |
| HSTS header is present | Pass |
| `X-Frame-Options: DENY` is present | Pass |
| `X-Content-Type-Options: nosniff` is present | Pass |
| Referrer policy is present | Pass |
| Container reports running status | Pass |

Representative API index response:

```json
{
  "endpoints": [
    "POST /api/v1/qr/url",
    "POST /api/v1/qr/vcard",
    "POST /api/v1/qr/wifi",
    "POST /api/v1/qr/calendar",
    "POST /api/v1/qr/text",
    "POST /api/v1/qr/file",
    "POST /api/v1/qr/number",
    "POST /api/v1/qr/email",
    "POST /api/v1/qr/sms",
    "POST /api/v1/qr/geolocation",
    "POST /api/v1/batch/{type}"
  ],
  "name": "QR Code API",
  "version": "v2.5.0-hardened"
}
```

## Kubernetes Validation

The Kubernetes manifests pass strict `kubeconform` validation.

The Deployment now adds:

```yaml
volumeMounts:
  - name: tmp
    mountPath: /tmp
volumes:
  - name: tmp
    emptyDir:
      sizeLimit: 16Mi
```

This supports Excelize temporary worksheet/shared-string files while retaining the read-only root filesystem.

A live Kubernetes XLSX batch test could not be completed in this environment because no Kubernetes runtime was supplied. The manifest and writable `/tmp` mount are validated structurally; a live cluster test remains a final promotion check.

## RC Regression Coverage

The stable source retains the RC baseline controls:

- API-key minimum and placeholder/entropy validation
- Fixed-size constant-time API-key comparison
- Explicit trusted proxy CIDR handling
- Request, upload, logo, batch, XLSX, ZIP, and payload limits
- Streaming XLSX row processing
- In-memory rate-limiter growth controls
- Browser CSP and response hardening
- Scratch-runtime, non-root, capability-dropped, read-only container controls
- Kubernetes isolation controls
- URL, geolocation, SMS, and Calendar payload validation
- Workato connector API-key hint corrected to 32 characters

The existing RC test report records the broader API, batch, browser, keyless-website, and Calendar recheck coverage.

## Stable Promotion Limitations

- No `v2.5.0-hardened` Git tag exists in the local or remote repository.
- No stable GHCR manifest exists for `ghcr.io/faolanbig/qr-code-api-server:v2.5.0-hardened`.
- The local stable-identity image was not signed or published.
- The Docker publishing workflow must be exercised from a final merge commit carrying exactly one stable release tag.
- A live Kubernetes XLSX batch test remains to be completed with the final stable image.
- The final published digest must be verified with Cosign, SBOM, and provenance checks before stable publication.

## Final Test Verdict

**PASS for source and local stable-identity validation.**

**PENDING for external stable tag, GHCR publication, final digest verification, signature/provenance verification, and live Kubernetes XLSX validation.**
