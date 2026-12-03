# Security Review Report

**Repository:** `FaolanBig/qr-code_api_server`

**Review date:** 2026-12-03

**Target release:** `v2.5.0-hardened` (stable; referenced in the request as `v2.5.0_hardened`)

**RC baseline:** [SECURITY-REVIEW_v2.5.0-hardened-rc.md](SECURITY-REVIEW_v2.5.0-hardened-rc.md)

**RC testing baseline:** [TEST_REPORT_v2.5.0-hardened-rc.md](../testing/TEST_REPORT_v2.5.0-hardened-rc.md)

**Reviewed branch:** `release_version_v2.5.0-hardened`

**Reviewed HEAD:** `b3b86236cbfa123d6460c7a1e6385bb7d96dcfd5`

**RC baseline tag:** `v2.5.0-hardened-rc` at `0193450489412c4b51145f245550057cc1f2b118`

**Final decision:** **NOT READY for stable publication**

## Executive Summary

The hardened application code and the fixes carried from the release-candidate review are in good shape: no high-confidence source-code, dependency, authentication, proxy-trust, input-validation, or resource-boundary vulnerability remains in the reviewed changes.

The release was initially **blocked from stable publication** because the stable tag and image had not been promoted. The source-level release gaps identified by the initial pass have now been remediated:

1. Stable release identity has replaced RC identity in active source, UI, API, OpenAPI, Docker, Compose, Kubernetes, and deployment references.
2. Docker publishing now derives the tag from the release branch and requires it to exist exactly on the built commit.
3. The Kubernetes manifest has a size-limited writable `/tmp` `emptyDir` for XLSX temporary-file behavior.
4. The Workato API-key hint now matches the server's 32-character minimum.

External promotion gates remain: no `v2.5.0-hardened` Git tag or GHCR manifest currently exists, and the final stable image digest has not yet been built or verified. The stable image and tag must be created from a final reviewed commit before stable publication.

Code readiness and release-process readiness are separate conclusions. The application is hardened in source and test coverage, but the stable release should not be published until the final artifact identity and promotion controls are complete.

## Release Findings

| # | Severity | File | Lines | Vulnerability | Confidence |
|---|----------|------|-------|---------------|------------|
| 1 | 🟠 HIGH | [.github/workflows/docker.yml](/home/fb/repos/qr-code_api_server/.github/workflows/docker.yml) | 29-67 | Stable tag and image promotion has not been performed; source workflow now requires an exact semantic stable tag at the built commit | 10/10 |
| 2 | 🟡 MEDIUM | [Dockerfile](/home/fb/repos/qr-code_api_server/Dockerfile) | 15 | Stable OCI/source identity is updated; final stable Git tag and GHCR manifest remain external promotion steps | 10/10 |
| 3 | 🟡 MEDIUM | [deployment.yaml](/home/fb/repos/qr-code_api_server/deploy/kubernetes/deployment.yaml) | 56-81 | Kubernetes `/tmp` remediation added; focused Kubernetes runtime recheck is still required | 9/10 |
| 4 | ⚪ LOW | [connector.rb](/home/fb/repos/qr-code_api_server/workato/connector.rb) | 21 | Workato hint corrected from 16 to 32 characters | 10/10 |

The finding table covers release-blocking integrity and deployment gaps. It does not mean that a critical or high-severity vulnerability was found in the application source.

## Detailed Findings

### 1. Docker Publication Does Not Bind the Artifact to an Approved Stable Tag or Commit

**Severity:** HIGH

**Status:** Source control remediated; stable artifact promotion pending

**Historical evidence:**

- The workflow checks out the pull-request result and selects `git tag --sort=-creatordate | sed -n '1p'` in [.github/workflows/docker.yml](/home/fb/repos/qr-code_api_server/.github/workflows/docker.yml:29).
- It accepts any valid Docker-tag-shaped newest tag; it does not require `v2.5.0-hardened`, verify that the tag points to `HEAD`, or reject RC tags.
- The build and push step publishes a tag derived from that result and signs the resulting digest in [.github/workflows/docker.yml](/home/fb/repos/qr-code_api_server/.github/workflows/docker.yml:45).

**Impact:** The workflow can build an approved or unapproved merge commit but apply a label from the newest, unrelated, or release-candidate tag. Operators can then verify a signature or provenance entry for the digest while being unable to prove that the digest corresponds to the stable source revision identified by the release.

**Remediation applied:**

- On stable promotion, pass an explicit stable release tag or stable Git commit to the workflow.
- Require the tag to point exactly to the commit being built.
- Reject RC, mutable, or unexpected tag names.
- Build once, obtain the output digest, publish only that digest and approved aliases, and sign the digest.
- Verify the Cosign signature, SBOM, and provenance before promotion.
- Require the source commit and release tag to match.
- Require exactly one tag on the built commit.
- Require a semantic stable tag and reject RC tags.
- Re-run the workflow and confirm that `v2.5.0-hardened@sha256:<digest>` represents the reviewed commit.

### 2. RC Identity Has Not Been Promoted to Stable Release Identity

**Severity:** MEDIUM

**Status:** Remediated

**Initial evidence:**

- The Docker image OCI label, Compose default, Kubernetes image, API index, OpenAPI, browser UI, and documentation identified the RC.
- Repository-wide search found 26 RC identity matches across 11 files outside vendored code.

**Remediation:**

- The Docker image OCI label now identifies `v2.5.0-hardened` in [Dockerfile](/home/fb/repos/qr-code_api_server/Dockerfile:15).
- Compose, Kubernetes, API, OpenAPI, browser UI, README, deployment documentation, and the stable release note now use the stable identifier.
- The remaining RC references are confined to historical RC files and baseline references in this report.

**Release-state evidence:** The local and remote `v2.5.0-hardened-rc` tag exists, while no local or remote stable `v2.5.0-hardened` tag exists. A GHCR manifest check found the RC image but found no stable image manifest.

**Impact:** Operators can accidentally deploy RC-labeled artifacts or an API/UI release that reports an identifier inconsistent with the source and tested image. This weakens release provenance and can invalidate support, rollback, and incident-response records.

**Remaining promotion requirement:**

- Create and verify the stable Git tag `v2.5.0-hardened` using the repository's existing hyphenated naming convention.
- Build and publish the stable image after the final stable commit and tag.
 - Capture, sign, and verify the immutable digest.

If `v2.5.0_hardened` with an underscore is intentional rather than a typographical variant, it must be made consistent across Git tags, OCI metadata, image tags, API metadata, documentation, and tests. The repository convention currently uses hyphens.

### 3. Kubernetes XLSX Processing Can Lack a Writable Temporary Directory

**Severity:** MEDIUM

**Status:** Remediated

**Remediation evidence:**

- XLSX parsing sets `TmpDir: "/tmp"` in [batch.go](/home/fb/repos/qr-code_api_server/internal/httpserver/batch.go:350).
- The Kubernetes Deployment now mounts a size-limited `emptyDir` at `/tmp` in [deployment.yaml](/home/fb/repos/qr-code_api_server/deploy/kubernetes/deployment.yaml:56).
- Docker Compose also provides a bounded writable `/tmp` tmpfs in [compose.yaml](/home/fb/repos/qr-code_api_server/compose.yaml).

**Impact:** XLSX batches may fail or degrade in Kubernetes when Excelize needs a temporary file for worksheet or shared-string data. This is primarily an availability and consistency issue, but it can undermine a core advertised batch feature under the hardened deployment model.

**Required verification:**

- Rebuild or run the Kubernetes manifest and retest XLSX batch processing under the read-only root filesystem and size-limited `/tmp` conditions.

### 4. Workato API-Key Hint Is Weaker Than the Server Requirement

**Severity:** LOW

**Status:** Remediated

**Remediation evidence:**

- The Workato connector hint now requires at least 32 characters in [connector.rb](/home/fb/repos/qr-code_api_server/workato/connector.rb:21).
- The server requires at least 32 characters in [config.go](/home/fb/repos/qr-code_api_server/internal/config/config.go:128).

**Impact:** A 16-to-31-character key appears valid in the connector guidance but is rejected by the server. It is also inconsistent release documentation that can lead operators to use a weaker key in automation setup.

**Verification:** Connector guidance now matches the enforced server minimum.

## RC Baseline Remediation Status

The following hardening areas identified in the RC report remain remediated and are part of the stable-release candidate:

| Area | RC status | Stable-branch evidence |
|---|---|---|
| Predictable API keys | Remediated | Startup requires at least 32 characters, rejects placeholders, and rejects low-distinct-character values |
| API-key comparison | Remediated | Bearer and `X-API-Key` verification uses fixed-size constant-time comparison |
| Proxy trust | Remediated | Forwarding headers are ignored unless the direct peer matches an explicitly configured CIDR |
| Request and batch resource bounds | Remediated | JSON/multipart, uploads, logos, payloads, ZIP output, CSV/XLSX inputs, and batch item counts are bounded |
| XLSX parsing | Remediated in application | Excelize uses streaming rows and 12 MiB unzip plus 8 MiB XML limits |
| Rate-limiter growth | Remediated | In-memory state is capped at 10,000 clients with stale and oldest-entry eviction |
| Browser protections | Remediated | Framing, CSP, nosniff, referrer, permissions, cache, and HSTS policies are set |
| Container isolation | Remediated | Scratch runtime, numeric non-root user, read-only root support, dropped capabilities, and no-new-privileges |
| Kubernetes isolation | Remediated | Workload isolation is present and `/tmp` is mounted from a 16 MiB `emptyDir` |
| Dependency/toolchain versions | Remediated | `govulncheck` reports no vulnerabilities |
| URL and numeric payload edge cases | Remediated | URL credentials/opaque URLs and non-finite geolocation values are rejected |
| Calendar range handling | Remediated | Reversed and equal timed/all-day ranges are rejected in source and UI |

No finding in this report claims that the RC fixes themselves failed. The remaining findings concern the stable promotion and deployment details.

## Application Security Controls Verified

The following controls are confirmed in source or focused tests:

- `/api/v1/*` remains protected unless keyless website mode is explicitly enabled.
- Keyless website routes do not disable bare `/api/v1/*` authentication.
- JSON rejects unknown fields and trailing JSON values.
- Request bodies are capped to 12 MiB.
- Multipart parsing, logo uploads, batch uploads, and ZIP output have explicit limits.
- QR size, recovery level, payload size, logo signature, dimensions, and file payload size are bounded.
- URL payloads reject credentials and unsupported schemes.
- Calendar ranges reject equal or reversed times.
- Geolocation values reject NaN, infinities, and out-of-range coordinates.
- Trusted proxy CIDRs reject all-address trust.
- Security headers include CSP, HSTS, framing controls, permissions, nosniff, and referrer policy.
- The scratch container runs as `65532:65532` and drops Linux capabilities.
- Kubernetes disables privilege escalation, service-account token mounting, host namespaces, and host networking.
- Network exposure, TLS, and cluster-wide rate limits remain explicit operator responsibilities.

## Validation Performed

| Check | Result |
|---|---|
| `go test ./...` | Pass |
| `go test -race ./...` | Pass |
| `go vet ./...` | Pass |
| `go build ./...` | Pass |
| `govulncheck ./...` | Pass; no vulnerabilities found |
| `ruby workato/test_connector.rb` | Pass; 3 runs, 12 assertions |
| Docker Compose configuration with generated API key | Pass |
| `kubeconform -strict -summary deploy/kubernetes/*.yaml` | Pass; 3 valid resources |
| Stable-identity local Docker build | Pass; image metadata reports `v2.5.0-hardened` |
| Stable container smoke test with read-only root and 16 MiB `/tmp` tmpfs | Pass; health, ready, auth, 401s, headers, and healthcheck |
| GitHub remote stable-tag query | Fail for stable release; no stable tag |
| GHCR stable-image manifest query | Fail for stable release; image manifest unknown |
| GHCR RC-image manifest query | RC image found |
| Worktree and diff check | Pass; fixes applied cleanly with no whitespace errors |

The existing RC test report also records successful container, API, batch, keyless-website, security-header, health, and browser testing, plus successful re-testing of the timed Calendar fix.

The matching stable test report is [TEST_REPORT_v2.5.0-hardened.md](../testing/TEST_REPORT_v2.5.0-hardened.md).

The post-fix local stable-identity smoke test also confirmed:

- `/healthz` and `/readyz` return `200`.
- `/api/v1/` returns `200` with the configured key.
- Missing and wrong keys return `401`.
- The API index identifies `v2.5.0-hardened`.
- CSP, HSTS, nosniff, referrer, and frame protections are present.
- The numeric non-root runtime passes its container healthcheck.

## Residual Operator Requirements

The following items are real production controls but are not necessarily release blockers if documented and explicitly implemented:

1. Terminate TLS at a trusted ingress, load balancer, or gateway.
2. Overwrite forwarding headers at the ingress and set `TRUSTED_PROXY_CIDRS` only to trusted proxy source networks.
3. Apply cluster-wide gateway or ingress rate limiting in addition to the in-process limiter.
4. Apply Kubernetes NetworkPolicies for ingress and egress.
5. Use an external secret manager and rotate any key previously deployed as a placeholder or predictable value.
6. Pin the Kubernetes Deployment to an approved immutable image digest rather than a mutable version tag.
7. Verify Cosign signatures and build provenance before promotion or deployment.
8. Size-limit and verify writable `/tmp` storage if XLSX parsing is enabled.

## Stable-Release Gates

All of the following gates should be closed before stable publication:

1. Decide and standardize the exact stable release identifier. The repository convention indicates `v2.5.0-hardened`.
2. Update all RC identity references to the exact stable release identifier.
3. Add the stable release note and stable security/testing reports.
4. Add tag-to-commit and tag-name validation to the Docker publishing workflow.
5. Build the final stable commit, publish it once, and capture the immutable digest.
6. Sign and publish the final digest; verify SBOM and provenance.
7. Add a size-limited writable `/tmp` `emptyDir` to the Kubernetes Deployment or document it as an externally required volume.
8. Correct the Workato API-key hint and any other 16-character minimum references.
9. Re-run source tests and a focused container smoke test using the final stable digest.
10. Pin production manifests to the verified stable digest.
11. Create `v2.5.0-hardened` only after all source, workflow, image, and documentation gates pass.

## Final Security Verdict

**NOT YET READY for publication; source and local validation are complete, but final stable promotion is pending.**

The hardened application implementation is validated and has no confirmed critical or high-severity source-code vulnerability. The source release gaps found by this review have been corrected, including stable identity, tag-to-commit workflow controls, Kubernetes `/tmp`, and the Workato API-key hint.

Publication remains blocked only until the repository owner creates and verifies the `v2.5.0-hardened` tag and publishes a final stable GHCR image from that exact commit. The final stable digest must then be signed and verified, with SBOM and provenance confirmed, before stable release publication.
