# Deployment

## Docker

Pull:

```bash
docker pull ghcr.io/faolanbig/qr-code-api-server:v2.5.0-hardened-rc
```

Run:

```bash
docker run --rm \
  --name qr-code-api \
  --publish 127.0.0.1:8080:8080 \
  --env API_KEY="$(openssl rand -base64 32)" \
  ghcr.io/faolanbig/qr-code-api-server:v2.5.0-hardened-rc
```

The container image:

- Is built in a multi-stage Docker build.
- Uses a scratch runtime with no shell or package manager.
- Runs as the non-root numeric user `65532:65532`.
- Exposes port `8080`.
- Includes a Docker health check for `/healthz`.
- Includes `assets/fallback-logo.png` and validates it at startup.
- Includes `docs/openapi.yaml` and serves it publicly at `/openapi.yaml`.
- Is stateless and requires no mounted volumes.

For production, run containers with read-only root filesystems and resource limits where possible.

## Kubernetes

The manifests in `deploy/kubernetes/` are suitable as a starting point:

- `configmap.yaml`: listen, timeout, API-key, copyright, and logo settings
- `deployment.yaml`: two replicas, probes, resources, and security context
- `service.yaml`: internal port 80 mapped to container port 8080
- `kustomization.yaml`: apply all resources together

Create the Secret through the Kubernetes CLI or a secret manager:

```bash
kubectl -n default create secret generic qr-code-api \
  --from-literal=api-key="$(openssl rand -base64 32)"
```

Do not commit the Secret manifest or a real API key. `API_KEY` is always required and must contain at least 32 characters, must not contain known placeholder text, and must not have very low distinct-character entropy. The default `API_KEY_ENABLED=true` ConfigMap value makes the hosted website collect the API key. Set it to `false` to hide the key field and use the server-side website route; `/api/v1/*` remains API-key protected.

Apply configuration and workloads:

```bash
kubectl apply -f deploy/kubernetes/configmap.yaml
kubectl apply -f deploy/kubernetes/deployment.yaml
kubectl apply -f deploy/kubernetes/service.yaml

kubectl -n default rollout status deployment/qr-code-api
kubectl -n default get pods,service
```

Or apply the configured resources:

```bash
kubectl apply -k deploy/kubernetes
```

## Image

The example Deployment references:

```text
ghcr.io/faolanbig/qr-code-api-server:v2.5.0-hardened-rc
```

Use a versioned release tag or, preferably, an approved `ghcr.io/faolanbig/qr-code-api-server@sha256:<digest>` image reference. Replace the example version tag after verifying the published image signature and provenance.

## Logo configuration

The image includes `/app/assets/fallback-logo.png`, and the ConfigMap points `FALLBACK_LOGO_PATH` to it. Override the path by mounting or baking a replacement PNG and updating `FALLBACK_LOGO_PATH`.

The server validates the fallback PNG and fails startup if it is missing or invalid. `LOGO_MAX_BYTES` limits custom upload and Base64 PNG sizes and defaults to `1048576`. `OPENAPI_PATH` controls the specification file, which defaults to `/app/docs/openapi.yaml` in Kubernetes and `docs/openapi.yaml` locally.

Set `WEBSITE_LOGO_PATH` to an optional separate PNG path to replace the website header mark and browser tab favicon. It does not affect logos inserted into QR codes. Mount or bake the PNG at that path; the server validates it at startup and fails if it is missing or invalid.

For a read-only container, mount a writable `/tmp` only if needed. Logo decoding does not write logo files or temporary data.

## Network security

The general rate limit is enabled by default: each IP may make 60 requests per 60-second window. Configure it with `RATE_LIMIT_ENABLED`, `RATE_LIMIT_REQUESTS`, and `RATE_LIMIT_WINDOW`; exceeding the limit returns `429 Too Many Requests` with `Retry-After` and `X-RateLimit-*` headers. This limit is applied independently in each server process and is therefore per replica unless traffic is governed consistently upstream.

Proxy headers are ignored by default. When a trusted ingress or reverse proxy is used, set `TRUSTED_PROXY_CIDRS` to a comma-separated list of its source networks. Configure the proxy to overwrite `X-Real-IP` and `X-Forwarded-For`; never use `0.0.0.0/0` or `::/0` because the application rejects all-address trust.

The example Service is ClusterIP-only. In production:

1. Deploy an ingress or API gateway.
2. Enforce HTTPS/TLS at the ingress.
3. Apply ingress allow-lists or network policies as appropriate.
4. Keep the API key out of source-control manifests.
5. Consider rate limiting at the gateway.

## Probe behavior

- `/healthz`: process liveness
- `/readyz`: readiness signal
- Startup probe: 12 attempts with five-second intervals
- Readiness probe: every 10 seconds
- Liveness probe: every 20 seconds

## Rotation

Rotate the API key by updating the `qr-code-api` Secret:

```bash
kubectl -n default create secret generic qr-code-api \
  --from-literal=api-key="a-new-random-key-at-least-16-characters" \
  --dry-run=client -o yaml | kubectl apply -f -

kubectl -n default rollout restart deployment/qr-code-api
```

## Scaling

The service is stateless, so replicas can scale horizontally. Generation is CPU and memory bounded. Add resource limits based on observed payload sizes and request volume.
