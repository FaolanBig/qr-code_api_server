# Security Review Report

**Repository:** `FaolanBig/qr-code_api_server`  
**Review date:** 2026-12-02  
**Scope:** Full repository, application code, frontend assets, Workato connector, Docker and Compose configuration, Kubernetes manifests, GitHub Actions workflow, dependencies, and public deployment behavior.

## Executive Summary

The repository was reviewed for public Internet exposure and remediated across application, dependency, container, proxy, batch-processing, and deployment surfaces.

The initial high-priority issues were predictable API-key manifests, mutable supply-chain references, vulnerable direct dependencies/toolchain, unrestricted proxy-header trust, and resource bounds for uploads, batches, XLSX parsing, and PNG processing. Those findings were addressed in this review.

No critical or high-severity vulnerability remains in the reviewed code and dependency set. The remaining deployment risks are operational requirements: TLS termination, trusted ingress proxy configuration, gateway rate limits/network policy, and image/signature verification.

## Findings and Remediation

### 1. Predictable default API key

**Initial severity:** HIGH  
**Status:** Remediated  
**Initial locations:** `.env.example`, `deploy/kubernetes/secret.example.yaml`, `deploy/kubernetes/kustomization.yaml`, `internal/config/config.go`, `internal/httpserver/middleware.go`

**Risk:** A deployed Secret or `.env` copied unchanged would expose the `/api/v1` API with a public or predictable placeholder key.

**Remediation:**

- The sample Kubernetes Secret was removed and Kustomization no longer deploys a Secret.
- `.env.example` leaves `API_KEY` empty.
- Startup now requires a key of at least 32 characters.
- Startup rejects known placeholder text and low distinct-character values.
- API-key candidates are bounded and compared directly against the configured key using fixed-size constant-time byte comparison.
- Kubernetes and Docker deployment examples now use Secret generation with `openssl rand -base64 32`.

### 2. Mutable build and runtime artifacts

**Initial severity:** HIGH  
**Status:** Remediated  
**Initial locations:** `Dockerfile`, `compose.yaml`, `deploy/kubernetes/deployment.yaml`, `.github/workflows/docker.yml`

**Risk:** Mutable tags and unverified deployment references could allow an upstream or registry compromise to change the running application without source changes.

**Remediation:**

- Go is pinned to `1.27.4` and the build base is pinned to an immutable digest.
- The runtime is a `scratch` image with no shell or package manager.
- Docker Compose uses a versioned image by default and requires an explicitly supplied API key.
- Kubernetes uses a versioned image reference; the deployment no longer defaults to `latest`.
- GitHub Actions checkout and publish steps use pinned commit SHAs where applicable.
- Docker builds publish SBOM and build-provenance metadata.
- Production documentation requires digest verification and Cosign signature verification.

### 3. Vulnerable direct dependencies and toolchain

**Initial severity:** HIGH  
**Status:** Remediated  
**Initial locations:** `go.mod`, `go.sum`, `Dockerfile`, `internal/httpserver/batch.go`

**Risk:** The prior Chi, Excelize, indirect crypto, and Go toolchain versions contained known denial-of-service or integrity vulnerabilities.

**Remediation:**

- Upgraded Chi to `v5.5.0`.
- Upgraded Excelize to `v2.11.1`.
- Upgraded `golang.org/x/crypto` to `v0.59.0`.
- Set the Go module and build toolchain to Go `1.27.4`.
- Regenerated the vendor tree.
- Ran `govulncheck`; the final scan reports no vulnerabilities.

### 4. Untrusted proxy headers

**Initial severity:** MEDIUM  
**Status:** Remediated  
**Locations:** `internal/httpserver/server.go`, `internal/httpserver/middleware.go`, `internal/config/config.go`

**Risk:** Chi `RealIP` could accept client-supplied forwarding headers and allow rate-limit identity spoofing or misleading logs when the service is directly reachable.

**Remediation:**

- Removed unconditional Chi `RealIP` middleware.
- Added explicit `TRUSTED_PROXY_CIDRS` configuration.
- Proxy forwarding headers are ignored unless the direct peer belongs to an explicitly configured trusted CIDR.
- Added parsing and rejection of invalid CIDRs and all-address trust (`0.0.0.0/0`, `::/0`).
- Added tests for trusted and untrusted forwarding headers.

### 5. Batch and XLSX denial-of-service exposure

**Initial severity:** HIGH  
**Status:** Remediated  
**Locations:** `internal/httpserver/batch.go`, `internal/httpserver/server.go`

**Risk:** Large batch requests and malformed or oversized XLSX files could consume excessive CPU or memory.

**Remediation:**

- Bounded JSON, multipart, logo, and batch file payload sizes.
- Limited batch items to a configurable maximum of 100 by default and 1,000 at configuration level.
- Limited CSV/XLSX columns to 100.
- Limited the generated ZIP to 64 MiB.
- Replaced eager XLSX row materialization with the streaming row iterator.
- Added Excelize unzip and worksheet XML limits and `/tmp` isolation.
- Added bounded logo and PNG dimensions.
- Added bounded QR payload size and bounded startup file reads.
- Added temporary-file cleanup for multipart requests.

### 6. In-memory rate-limiter growth

**Initial severity:** MEDIUM  
**Status:** Remediated  
**Locations:** `internal/httpserver/middleware.go`

**Risk:** A public service could accumulate unbounded client identities in the in-process fixed-window map.

**Remediation:**

- Added a 10,000-client cap.
- Evicts expired entries and then the oldest window when full.
- Preserved independent per-replica behavior and documented that gateway limits are still required for consistent cluster-wide policy.

### 7. Missing browser and response hardening

**Initial severity:** MEDIUM  
**Status:** Remediated  
**Locations:** `internal/httpserver/middleware.go`

**Risk:** The browser surface could be framed unnecessarily or lack additional response protections.

**Remediation:**

- Restricted framing to `/embed` and explicit embed query usage.
- Set `X-Frame-Options`, `X-Content-Type-Options`, `Referrer-Policy`, `Permissions-Policy`, `Cross-Origin-Opener-Policy`, `X-Permitted-Cross-Domain-Policies`, and `Strict-Transport-Security`.
- Set `Cache-Control: no-store` for API responses.
- Retained `Content-Security-Policy` allow-list rules for the hosted and embedded UI.

### 8. Container and Kubernetes attack surface

**Initial severity:** MEDIUM  
**Status:** Remediated  
**Locations:** `Dockerfile`, `compose.yaml`, `deploy/kubernetes/deployment.yaml`, `deploy/kubernetes/kustomization.yaml`, `deploy/kubernetes/service.yaml`

**Risk:** Mutable, shell-bearing, privileged, or weakly isolated runtime configuration could enlarge a container compromise.

**Remediation:**

- Scratch runtime image.
- Numeric non-root user `65532:65532`.
- Read-only root filesystem support.
- Dropped Linux capabilities.
- `no-new-privileges`.
- Runtime default seccomp in Kubernetes.
- Disabled service-account token mounting and host namespace sharing.
- Added Kubernetes CPU/memory requests and limits.
- Added Compose memory, CPU, PID, tmpfs, and read-only limits.
- Removed the predictable Kustomization Secret resource.
- Added `appProtocol: http` to the internal Service.

### 9. URL and numeric payload edge cases

**Initial severity:** LOW  
**Status:** Remediated  
**Locations:** `internal/qrcode/payload.go`, `internal/qrcode/payload_test.go`

**Risk:** Userinfo credentials or non-finite geolocation values could produce surprising payloads.

**Remediation:**

- Rejected URL credentials and opaque URLs.
- Rejected `NaN` and infinite geolocation coordinates.
- Added line-break normalization for SMS bodies.

## Residual Deployment Requirements

These items cannot be completely enforced from application source and must be configured by the operator:

1. Terminate TLS at a trusted ingress, load balancer, or gateway.
2. Strip or overwrite forwarding headers at the ingress and set `TRUSTED_PROXY_CIDRS` only to the ingress source networks.
3. Apply gateway or ingress rate limiting in addition to the in-process limiter.
4. Apply Kubernetes NetworkPolicies to restrict ingress and egress.
5. Verify Cosign signatures and SLSA/build provenance before promoting or deploying images.
6. Pin Kubernetes Deployment images to an approved immutable digest after each release.
7. Use an external secret manager and rotate any API key that was previously deployed as a placeholder.
8. Ensure `/tmp` is writable and size-limited when XLSX parsing can be exercised under a read-only container.

## Validation

The following checks pass:

- `go test ./...`
- `go test -race ./...`
- `go vet ./...`
- `go build ./...`
- `govulncheck ./...`
- `ruby workato/test_connector.rb`
- `kubeconform -strict -summary deploy/kubernetes/configmap.yaml deploy/kubernetes/deployment.yaml deploy/kubernetes/service.yaml`
- Docker Compose configuration validation with a generated temporary API key.
- Docker image build for the final scratch runtime.
- Container smoke test for startup, health, security headers, numeric non-root user, read-only root filesystem, dropped capabilities, and no-new-privileges.

The final `govulncheck` scan reports no vulnerabilities.

## Security Configuration Checklist

- Generate `API_KEY` with `openssl rand -base64 32`.
- Keep `API_KEY` only in a Secret or secret manager.
- Leave `TRUSTED_PROXY_CIDRS` empty unless a trusted reverse proxy is used.
- Configure the proxy to overwrite forwarding headers.
- Terminate HTTPS externally; do not expose plaintext HTTP publicly.
- Configure ingress and application rate limits.
- Set Kubernetes and container memory/CPU limits appropriate to traffic.
- Verify image signatures and provenance before deployment.
- Replace version tags with immutable image digests in production.
- Rotate the key if a placeholder or old value may have been exposed.
