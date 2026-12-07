# Security Review Report

**Repository:** `FaolanBig/qr-code_api_server`

**Review date:** 2026-12-03

**Target release:** `v2.5.0-hardened`

**Reviewed branch:** `release_version_v2.5.0-hardened`

**Reviewed HEAD:** `94c9488`

**RC baseline:** `v2.5.0-hardened-rc`, commit `0193450489412c4b51145f245550057cc1f2b118`

**RC security report:** [SECURITY-REVIEW_v2.5.0-hardened-rc.md](SECURITY-REVIEW_v2.5.0-hardened-rc.md)

**RC test report:** [TEST_REPORT_v2.5.0-hardened-rc.md](../testing/TEST_REPORT_v2.5.0-hardened-rc.md)

## Executive Summary

Release `v2.5.0-hardened` presents a **security-ready** posture for stable publication.

The release retains the hardened controls introduced in the release-candidate review and adds current stable release identity to the application, Docker image metadata, Compose, Kubernetes, OpenAPI, Web UI, documentation, and Workato integration.

No confirmed critical or high-severity vulnerability was identified in the application, dependency set, batch-processing path, browser surface, container configuration, or Kubernetes starting manifests. No confirmed vulnerability was found that should prevent stable publication from a source-security perspective.

The following checks pass:

- Complete Go test suite
- Race-enabled Go test suite
- `go vet`
- `go build`
- `govulncheck`
- Workato connector tests
- Docker Compose configuration validation
- Strict Kubernetes manifest validation
- Container startup, health, authentication, security-header, and read-only root smoke testing

The stable release still requires ordinary operator security controls for public deployment: TLS termination, trusted proxy configuration, gateway/ingress rate limits, Kubernetes NetworkPolicies, secret management, and immutable image promotion. These are documented residual requirements rather than application defects.

For this report, stable Git-tag creation, Docker workflow tag/commit binding, and GHCR image availability are intentionally not treated as security findings or release blockers. They are promotion activities to be completed by the release owner.

## Final Decision

**READY FROM A SECURITY PERSPECTIVE**

The release is suitable for publication as a security-hardened stable release after the release owner's normal artifact-promotion steps are completed.

This decision covers the source, application dependencies, runtime configuration, and repository deployment examples reviewed at `94c9488`. It does not replace a final-digest verification of the published image.

## Scope

The review covers:

- API authentication and key handling
- Public and keyless website routes
- Forwarded-header and trusted-proxy behavior
- Rate limiting
- JSON, multipart, CSV, XLSX, logo, QR payload, and batch ZIP boundaries
- Browser framing, CSP, cache, permissions, and response headers
- Container and Kubernetes isolation
- Dependencies and the Go toolchain
- Docker, Compose, Kubernetes, Workato, OpenAPI, and deployment documentation
- The RC-to-stable remediation delta

## RC Baseline Remediation Status

The RC review identified and remediated application, dependency, proxy, upload, browser, container, and deployment-hardening issues. The remediations remain present in the stable source.

| RC area | Stable status | Evidence |
|---|---|---|
| API-key defaults and entropy | Remediated | [config.go](/home/fb/repos/qr-code_api_server/internal/config/config.go) requires at least 32 characters and rejects placeholders and low-distinct-character values |
| API-key verification | Remediated | [middleware.go](/home/fb/repos/qr-code_api_server/internal/httpserver/middleware.go:215) accepts `X-API-Key` or bearer authentication and uses fixed-size constant-time comparison |
| Trusted proxy handling | Remediated | [middleware.go](/home/fb/repos/qr-code_api_server/internal/httpserver/middleware.go:143) ignores forwarding headers unless the direct peer is in an explicitly trusted CIDR |
| Resource limits | Remediated | JSON and multipart payloads, logos, QR payloads, batch items, CSV/XLSX inputs, worksheets, and ZIP output are bounded |
| XLSX denial-of-service exposure | Remediated | [batch.go](/home/fb/repos/qr-code_api_server/internal/httpserver/batch.go:343) uses Excelize streaming rows and bounded unzip/XML limits |
| Rate-limiter growth | Remediated | [middleware.go](/home/fb/repos/qr-code_api_server/internal/httpserver/middleware.go:25) caps the in-process map at 10,000 clients and evicts stale or oldest entries |
| Browser hardening | Remediated | [middleware.go](/home/fb/repos/qr-code_api_server/internal/httpserver/middleware.go:238) sets CSP, HSTS, framing controls, nosniff, referrer, permissions, and cache policies |
| Container isolation | Remediated | [Dockerfile](/home/fb/repos/qr-code_api_server/Dockerfile) uses a scratch runtime, numeric non-root user, and no shell or package manager |
| Kubernetes isolation | Remediated | [deployment.yaml](/home/fb/repos/qr-code_api_server/deploy/kubernetes/deployment.yaml) disables privilege escalation, drops capabilities, uses runtime-default seccomp, disables service-account token mounting, and mounts writable `/tmp` storage |
| Dependency and toolchain risk | Remediated | [go.mod](/home/fb/repos/qr-code_api_server/go.mod) pins the toolchain and direct dependency versions; `govulncheck` reports no vulnerabilities |
| Payload edge cases | Remediated | URL credentials and opaque URLs, non-finite geolocation values, invalid calendar ranges, and SMS line breaks are validated |

## Authentication and Authorization

### API-key handling

The API key is:

- Required at startup, regardless of hosted-website key mode
- Limited to 32--1024 characters
- Rejected if it contains known placeholder text
- Rejected if it has fewer than eight distinct characters
- Accepted only through `X-API-Key` or `Authorization: Bearer`
- Compared using a fixed-size, constant-time representation

The bare `/api/v1/*` route remains protected by API-key middleware. Keyless website mode is explicit and only affects server-side `/website/api/v1/*` routes. It does not disable authentication for `/api/v1/*`.

**Assessment:** Strong for this application's single shared API-key model.

### Authorization scope

The service has no per-user or role model. All valid API-key holders receive the same QR-generation capabilities. This is an appropriate model for the documented deployment, but key distribution and rotation remain operational responsibilities.

**Assessment:** No authorization defect found for the intended bearer-key design.

## Proxy and Rate-Limit Trust

Forwarding headers are ignored by default. Forwarding headers are considered only when the direct peer belongs to a configured trusted proxy CIDR. Invalid CIDRs, duplicate CIDRs, and all-address trust are rejected.

The in-process fixed-window limiter:

- Applies independently per identified client
- Defaults to 60 requests per minute
- Exposes limit, remaining, reset, and retry headers
- Caps client state at 10,000 entries
- Evicts expired entries
- Evicts the oldest entry when the client map is full

**Assessment:** The application uses a sensible safe default. Direct Internet exposure should leave `TRUSTED_PROXY_CIDRS` empty and proxy-cluster deployments must correctly overwrite forwarding headers.

For consistent multi-replica behavior, gateway or ingress rate limiting is still required. The in-process limiter is per process and is not a cluster-wide control.

## Request and Resource Boundaries

### Request and upload limits

JSON and multipart requests are limited to 12 MiB. Individual logos are limited by `LOGO_MAX_BYTES`, defaulting to 1 MiB. Logo PNGs must be between 16x16 and 1024x1024 pixels. QR payloads are limited to 4 KiB. File QR payloads accept at most 1024 decoded bytes.

Multipart temporary files are removed after request handling.

**Assessment:** Bounded and consistent across JSON and multipart surfaces.

### Batch processing

Batch generation:

- Defaults to 100 items and permits configuration up to 1000
- Rejects unsupported batch types
- Rejects malformed or oversized CSV/XLSX inputs
- Limits CSV/XLSX data to 100 columns
- Uses streaming XLSX row iteration
- Limits Excelize unzip total size to 12 MiB
- Limits worksheet/shared-string XML size to 8 MiB
- Limits the generated ZIP to 64 MiB

The ZIP is assembled in memory before the final size check. At the default item limit of 100, this is bounded by request limits and the container memory limit. Operators that deliberately raise `BATCH_MAX_ITEMS` toward 1000 should additionally verify container memory, gateway limits, and traffic patterns.

**Assessment:** No confirmed batch-processing vulnerability remains for the default configuration.

### Temporary storage

Excelize is configured with `/tmp`. Docker Compose mounts a 16 MiB `/tmp` tmpfs, and the Kubernetes Deployment mounts a size-limited 16 MiB `emptyDir` at `/tmp`.

**Assessment:** The read-only container deployments now have bounded temporary storage for XLSX processing. A live Kubernetes XLSX smoke test remains advisable for final environment validation.

## Payload Validation

The QR payload constructors enforce:

- HTTP/HTTPS-only absolute URLs
- No URL credentials
- No opaque URLs
- Valid Wi-Fi security modes
- Valid calendar date formats and chronological ranges
- Finite latitude and longitude values within geographic bounds
- SMS and vCard line-break handling
- Valid email syntax
- A digit in number payloads
- Filename and MIME line-break rejection
- Base64 validity and 1024-byte decoded-file limits

Payload size is rechecked before QR encoding.

**Assessment:** No confirmed injection or malformed-payload defect was found.

## Browser Security

The hosted and embedded UI receive:

- `Content-Security-Policy`
- `Strict-Transport-Security`
- `X-Frame-Options` where framing is denied
- `X-Content-Type-Options: nosniff`
- `Referrer-Policy: no-referrer`
- `Permissions-Policy`
- `Cross-Origin-Opener-Policy`
- `X-Permitted-Cross-Domain-Policies`
- `Cache-Control: no-store` for API routes

The `/embed` route and explicit `?embed=1` mode allow framing intentionally. The normal hosted root and API routes deny framing.

No permissive CORS policy is implemented. Direct cross-origin browser use of the API therefore remains disabled unless deployed behind a proxy that intentionally adds CORS behavior.

**Assessment:** Appropriate browser hardening for a key-protected API with an explicitly embeddable UI.

## Container and Kubernetes Security

### Container

The runtime:

- Uses a scratch base
- Runs as numeric user `65532:65532`
- Contains no shell or package manager
- Supports a read-only root filesystem
- Drops all Linux capabilities
- Uses `no-new-privileges`
- Includes bounded Compose memory, CPU, PID, and `/tmp` limits

The build stage uses Go `1.27.4` and a pinned Alpine build-base digest.

**Assessment:** The runtime attack surface is substantially reduced.

### Kubernetes

The starting manifest:

- Uses non-root execution
- Uses runtime-default seccomp
- Disables privilege escalation
- Drops capabilities
- Disables service-account token mounting
- Disables host network, PID, and IPC namespaces
- Applies CPU/memory requests and limits
- Mounts a bounded writable `/tmp`
- Uses startup, liveness, and readiness probes

The manifest does not include a NetworkPolicy or ingress configuration. Neither is automatically enforceable by the application.

**Assessment:** Suitable as a hardened starting deployment, not as a complete cluster security policy.

## Dependency and Supply-Chain Security

The current dependency set includes:

- Chi `v5.5.0`
- Excelize `v2.11.1`
- `golang.org/x/crypto v0.59.0`
- Go toolchain `1.27.4`
- Vendored dependencies

GitHub Actions and the container build base use pinned references or digests where applicable. The Docker workflow publishes SBOM and provenance metadata and signs the resulting image.

The final stable image and digest still require normal Cosign signature and provenance verification after publication.

**Assessment:** No known dependency vulnerability is reported by `govulncheck`.

## Logging and Error Handling

The application:

- Emits structured JSON request logs
- Logs method, path, status, duration, and remote address
- Does not log API-key values
- Uses structured JSON error responses
- Rejects unknown JSON fields
- Uses Chi's recovery middleware
- Uses bounded startup file reads
- Shuts down gracefully on process signals

**Assessment:** No confirmed secret disclosure or stack-trace exposure was found.

## Residual Deployment Requirements

These are operational controls, not source-code vulnerabilities:

1. Terminate TLS at a trusted ingress, load balancer, or gateway.
2. Strip or overwrite forwarding headers at ingress and configure `TRUSTED_PROXY_CIDRS` only for trusted proxy networks.
3. Apply ingress/gateway rate limiting in addition to the in-process limiter.
4. Apply Kubernetes NetworkPolicies for ingress and egress.
5. Store `API_KEY` in a Secret or secret manager.
6. Rotate any key that may have been deployed from a placeholder or predictable value.
7. Pin production deployments to an immutable image digest.
8. Verify Cosign signatures, SBOM, and provenance before deployment.
9. Run a live Kubernetes XLSX batch test with the final published image.
10. Apply container memory/CPU limits appropriate to configured batch limits and real traffic.

## Validation Performed

| Check | Result |
|---|---|
| `go test ./...` | Pass |
| `go test -race ./...` | Pass |
| `go vet ./...` | Pass |
| `go build ./...` | Pass |
| `govulncheck ./...` | Pass; no vulnerabilities found |
| `ruby workato/test_connector.rb` | Pass; 3 runs, 12 assertions |
| Docker Compose configuration validation | Pass |
| `kubeconform -strict -summary deploy/kubernetes/*.yaml` | Pass; 3 resources valid |
| RC container/API/browser test report | Pass for the reported RC test scope |
| Stable container smoke test | Pass for health, readiness, authentication, security headers, non-root runtime, and read-only root |
| Live Kubernetes XLSX batch test | Not completed in this environment |

## Stable-Release Security Readiness

The release is security-ready when evaluated against the RC findings and the stable source at `94c9488`.

No critical or high-severity security defect remains in the reviewed source. The remaining items are operator controls and environment-specific verification that should accompany a normal stable deployment process.

The release-owner activities omitted from this source-security verdict are:

- Creation of the stable Git tag
- Binding or publishing the stable Docker workflow artifact
- Publishing the stable GHCR image
- Final immutable-digest verification

These were excluded as requested and do not change the application-security conclusion.

## Final Security Verdict

**READY FROM A SECURITY PERSPECTIVE**

Release `v2.5.0-hardened` may be published as a security-hardened stable release, subject to the release owner's normal stable artifact promotion, signature/provenance verification, and production operator controls.
