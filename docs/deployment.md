# Deployment

## Docker

Pull:

```bash
docker pull ghcr.io/faolanbig/qr-code-api-server:latest
```

Run:

```bash
docker run --rm \
  --name qr-code-api \
  --publish 127.0.0.1:8080:8080 \
  --env API_KEY="replace-with-a-random-key-at-least-16-characters" \
  ghcr.io/faolanbig/qr-code-api-server:latest
```

The container image:

- Is built in a multi-stage Docker build.
- Contains Alpine BusyBox `/bin/sh` and `curl`.
- Runs as the non-root `app` user.
- Exposes port `8080`.
- Includes a Docker health check for `/healthz`.
- Includes `assets/fallback-logo.png` and validates it at startup.
- Includes `docs/openapi.yaml` and serves it publicly at `/openapi.yaml`.
- Is stateless and requires no mounted volumes.

For production, run containers with read-only root filesystems and resource limits where possible.

## Kubernetes

The manifests in `deploy/kubernetes/` are suitable as a starting point:

- `configmap.yaml`: listen, timeout, API-key, copyright, and logo settings
- `secret.example.yaml`: placeholder API-key Secret
- `deployment.yaml`: two replicas, probes, resources, and security context
- `service.yaml`: internal port 80 mapped to container port 8080
- `kustomization.yaml`: apply all resources together

Create the Secret through the Kubernetes CLI or a secret manager:

```bash
kubectl -n default create secret generic qr-code-api \
  --from-literal=api-key="replace-with-a-random-key-at-least-16-characters"
```

Do not apply `secret.example.yaml` with a real cluster. Replace the placeholder before applying it manually. `API_KEY` is always required and must contain at least 16 characters. The default `API_KEY_ENABLED=true` ConfigMap value makes the hosted website collect the API key. Set it to `false` to hide the key field and use the server-side website route; `/api/v1/*` remains API-key protected.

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
ghcr.io/faolanbig/qr-code-api-server:latest
```

Use `ghcr.io/faolanbig/qr-code-api-server:latest` as the published image, or change `spec.template.spec.containers[].image` to an approved immutable tag or digest.

## Logo configuration

The image includes `/app/assets/fallback-logo.png`, and the ConfigMap points `FALLBACK_LOGO_PATH` to it. Override the path by mounting or baking a replacement PNG and updating `FALLBACK_LOGO_PATH`.

The server validates the fallback PNG and fails startup if it is missing or invalid. `LOGO_MAX_BYTES` limits custom upload and Base64 PNG sizes and defaults to `1048576`. `OPENAPI_PATH` controls the specification file, which defaults to `/app/docs/openapi.yaml` in Kubernetes and `docs/openapi.yaml` locally.

Set `WEBSITE_LOGO_PATH` to an optional separate PNG path to replace the website header mark and browser tab favicon. It does not affect logos inserted into QR codes. Mount or bake the PNG at that path; the server validates it at startup and fails if it is missing or invalid.

For a read-only container, mount a writable `/tmp` only if needed. Logo decoding does not write logo files or temporary data.

## Network security

The general rate limit is enabled by default: each IP may make 60 requests per 60-second window. Configure it with `RATE_LIMIT_ENABLED`, `RATE_LIMIT_REQUESTS`, and `RATE_LIMIT_WINDOW`; exceeding the limit returns `429 Too Many Requests` with `Retry-After` and `X-RateLimit-*` headers. This limit is applied independently in each server process and is therefore per replica unless traffic is governed consistently upstream.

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
