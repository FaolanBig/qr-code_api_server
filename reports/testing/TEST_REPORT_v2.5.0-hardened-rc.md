# Local Test Report: QR Code API Server v2.5.0-hardened-rc

**Test date:** 2026-12-03

**Calendar fix recheck date:** 2026-12-03

**Target image:** `ghcr.io/faolanbig/qr-code-api-server:v2.5.0-hardened-rc`

**Resolved image digest:** `sha256:502ae537b5a78d0c3ac99cf55fa525245235c322c52fe77161a2eaf20cd24b9d`

**Fixed source commit:** `ebf774f9c99d66df736e4b2d12a4e3c78e5f2e4e`

**Local fixed-image test tag:** `qr-code-api-server:calendar-fixed-local`

**Local fixed-image ID:** `sha256:d2fe94b90a4c634273c43ec931a257b5c2139ce45be6038d8e634e25825b07cd`

**Docker:** Docker 29.10.1

**Host:** Linux

**Test endpoints:**

- Keyed container: `http://127.0.0.1:8080`
- Keyless-website container: `http://127.0.0.1:8081`
- Low-limit rate-container: `http://127.0.0.1:8082`

## Executive Summary

The original release image deployed and ran successfully in a read-only, non-root, capability-dropped container configuration. The API, batch processing, authentication, keyless website mode, all ten QR types, logo handling, security headers, health/readiness endpoints, and the Web UI passed local testing.

The initial test found one Web UI defect: timed Calendar events were submitted as `datetime-local` values instead of RFC3339 values. The source fix at commit `ebf774f9c99d66df736e4b2d12a4e3c78e5f2e4e` was rebuilt and retested. The Calendar defect is now resolved.

No other application, API, batch, Docker, or Web UI defect was found.

## Deployment Verification

| Check | Result |
|---|---|
| Exact requested image pulled | Pass |
| Container started from requested image tag | Pass |
| Read-only root filesystem | Pass |
| Container health check reports `healthy` | Pass |
| `/healthz` returns `200` | Pass |
| `/readyz` returns `200` | Pass |
| Numeric non-root runtime and dropped capabilities were preserved by the test command | Pass |

The keyed container was started with `API_KEY_ENABLED=true`, the keyless container with `API_KEY_ENABLED=false`, and the low-limit container with `RATE_LIMIT_REQUESTS=2`.

## API Test Results

### Public and Authentication Surfaces

| Test | Result |
|---|---|
| `GET /healthz` | Pass |
| `GET /readyz` | Pass |
| `GET /openapi.yaml` | Pass |
| `GET /` | Pass |
| `GET /embed` | Pass |
| `GET /?embed=1` | Pass |
| Embedded CSS and JavaScript assets | Pass |
| Website logo asset | Pass |
| `GET /api/v1/` with `X-API-Key` | Pass |
| `GET /api/v1/` with `Authorization: Bearer` | Pass |
| Missing API key | Pass: structured `401` |
| Wrong API key | Pass: `401` |
| Browser security headers | Pass |
| Image `X-Frame-Options` root framing behavior | Pass |
| Embed frame-ancestor behavior | Pass |

### QR Type Generation

All ten generation endpoints returned valid JSON with a PNG Base64 payload and `data:image/png;base64` data URI.

| Endpoint | JSON | Multipart |
|---|---|---|
| `/api/v1/qr/url` | Pass | Pass |
| `/api/v1/qr/vcard` | Pass | Pass |
| `/api/v1/qr/wifi` | Pass | Pass |
| `/api/v1/qr/calendar` timed and all-day | Pass | Pass |
| `/api/v1/qr/text` | Pass | Pass |
| `/api/v1/qr/file` | Pass | Pass |
| `/api/v1/qr/number` | Pass | Pass |
| `/api/v1/qr/email` | Pass | Pass |
| `/api/v1/qr/sms` | Pass | Pass |
| `/api/v1/qr/geolocation` | Pass | Pass |

Generated PNG data was Base64-decoded and verified by file type as PNG for representative responses.

### Validation and Resource Boundaries

| Test | Result |
|---|---|
| Size 128 accepted | Pass |
| Size 2048 accepted | Pass |
| Size 127 rejected | Pass |
| Size 2049 rejected | Pass |
| Invalid recovery value rejected | Pass |
| Invalid absolute URL rejected | Pass |
| Unknown JSON field rejected | Pass |
| Malformed JSON rejected | Pass |
| Missing required URL rejected | Pass |
| Missing vCard name rejected | Pass |
| Missing secured Wi-Fi password rejected | Pass |
| Invalid Calendar date rejected | Pass |
| Out-of-range geolocation coordinates rejected | Pass |
| Empty text rejected | Pass |
| Missing SMS phone rejected | Pass |
| Unsupported batch type rejected | Pass |
| 1024 decoded file bytes accepted | Pass |
| 1025 decoded file bytes rejected | Pass |
| 15x15 custom logo rejected | Pass |
| 16x16 custom logo accepted | Pass |

### Logo Handling

| Test | Result |
|---|---|
| Custom logo through JSON Base64 | Pass |
| Custom 512x512 logo through multipart `logo` | Pass |
| Custom 512x512 logo through multipart `logo_file` | Pass |
| 64x64 custom logo through the Web UI | Pass |
| Configured fallback logo | Pass |
| Invalid JSON-logo bytes rejected | Pass |
| Invalid multipart-logo bytes rejected | Pass |
| Logo metadata reports `custom` or `fallback` correctly | Pass |

### Batch Processing

| Test | Result |
|---|---|
| JSON `values` batch | Pass |
| JSON `items` batch | Pass |
| CSV multipart upload | Pass |
| XLSX multipart upload | Pass |
| Batch ZIP contains numbered PNG files | Pass |
| Batch ZIP contains `manifest.csv` | Pass |
| Mixed valid/invalid URL batch reports the invalid row in the manifest | Pass |
| 101-item batch rejected at configured maximum | Pass |
| Batch fallback logo | Pass |
| Batch multipart custom logo | Pass |
| Batch for text, vCard, Wi-Fi, Calendar, number, email, SMS, geolocation, and file | Pass |
| Empty batch rejected | Pass |
| Malformed batch JSON rejected | Pass |

### Keyless Website Mode

A separate container was tested with `API_KEY_ENABLED=false`.

| Test | Result |
|---|---|
| Key panel hidden | Pass |
| Keyless `/` website generation route | Pass |
| Keyless website batch route | Pass |
| Keyless `/embed` route | Pass |
| Bare `/api/v1/*` remains API-key protected | Pass |
| Bare `/api/v1/*` accepts the configured key | Pass |

### Rate Limiting

A separate container was run with a limit of 2 requests per minute.

| Test | Result |
|---|---|
| Third request returns `429 Too Many Requests` | Pass |
| `Retry-After` header present | Pass |
| `X-Ratelimit-Limit: 2` present | Pass |
| `X-Ratelimit-Remaining: 0` present | Pass |
| Structured JSON error body present | Pass |

## Web UI Test Results

| Area | Result |
|---|---|
| Big QR Studio loads with release version | Pass |
| Website logo and favicon asset load | Pass |
| API-key entry and status indicator | Pass |
| Live URL preview | Pass |
| Copy button | Pass |
| Preview copy with Enter/Space keyboard activation | Pass |
| PNG download control and filename | Pass |
| 64x64 custom PNG upload | Pass |
| Center fallback-logo behavior | Pass |
| Size slider updates preview metadata | Pass |
| Recovery selector updates generation | Pass |
| Missing required URL validation | Pass |
| Text form | Pass |
| vCard form | Pass |
| Wi-Fi form | Pass |
| Timed Event form | **Pass: `datetime-local` values converted to RFC3339** |
| All-day Event form | **Pass** |
| Email form | Pass |
| SMS form | Pass |
| Number form | Pass |
| Geolocation coordinate fields | Pass |
| OpenStreetMap embed and external map link | Pass |
| Small-file form and file upload | Pass |
| Batch mode switches to Manual | Pass |
| Pasted batch inputs become a 2-line pending batch | Pass |
| Batch Generate creates and enables ZIP download | Pass |
| Editing batch inputs invalidates stale ZIP download | Pass |
| CSV batch upload creates ZIP download | Pass |
| Keyless website UI | Pass |
| `/embed` compact layout | Pass |
| Desktop overflow navigation | Pass |
| Mobile navigation and no page-level horizontal overflow | Pass |

## Calendar Fix Recheck

### 1. Timed Event form `datetime-local` conversion

**Status:** Resolved

**Fix location:** [`collectValues()`](../../internal/httpserver/web/app.js:281) converts timed `start` and `end` values with `new Date(...).toISOString()`. The Event form still uses browser-native `datetime-local` controls, while the API receives RFC3339 values.

**Web UI recheck:**

- Timed Event generated successfully with HTTP `200`.
- The browser request contained RFC3339 values:

  ```json
  {
    "start": "2026-12-10T08:30:00.000Z",
    "end": "2026-12-10T09:30:00.000Z",
    "all_day": false
  }
  ```

- All-day Event generated successfully with HTTP `200`.
- All-day start and end values remained `YYYY-MM-DD` values:

  ```json
  {
    "start": "2026-12-24",
    "end": "2026-12-25",
    "all_day": true
  }
  ```

- A reversed timed range was blocked before submission with `Ends must be after Starts`.
- A reversed or equal range cannot be submitted to the API through the affected form.

**Direct API recheck:**

| Case | Result |
|---|---|
| Valid timed JSON Calendar | Pass: HTTP `200` |
| Reversed timed JSON range | Pass: HTTP `400`, `end must be after start` |
| Equal timed JSON range | Pass: HTTP `400`, `end must be after start` |
| Valid all-day JSON Calendar | Pass: HTTP `200` |
| Reversed all-day JSON range | Pass: HTTP `400`, `end must be after start` |
| Equal all-day JSON range | Pass: HTTP `400`, `end must be after start` |
| Timed multipart Calendar | Pass: HTTP `200` |
| All-day multipart Calendar | Pass: HTTP `200` |
| Timed batch Calendar | Pass: ZIP with PNG and manifest |
| All-day batch Calendar | Pass: ZIP with PNG and manifest |

The fixed container was deployed from a local rebuild with an image ID of `sha256:d2fe94b90a4c634273c43ec931a257b5c2139ce45be6038d8e634e25825b07cd`. It ran with a read-only root filesystem and Docker health status `healthy`.

## Repository Test Run

The complete Go test suite passed:

```text
github.com/FaolanBig/qr-code_api_server/cmd/server
github.com/FaolanBig/qr-code_api_server/internal/config
github.com/FaolanBig/qr-code_api_server/internal/httpserver
github.com/FaolanBig/qr-code_api_server/internal/qrcode
```

The reported test output was `ok` for all four packages.

## Test Limitations

- The automated browser environment could not open or grant the browser geolocation permission prompt. Manual latitude/longitude entry, the OpenStreetMap iframe, and the external OpenStreetMap link were verified. The **Use my current location** button was verified to initiate the browser permission state, but the OS/browser permission success path could not be completed in the headless environment.
- Clipboard copy was exercised in the local browser and returned `QR code copied to clipboard`; clipboard behavior remains subject to browser permissions outside localhost or in embedded contexts.
- No standalone local QR image decoder was installed. QR responses were verified by PNG decoding, dimensions, Base64 validity, and browser image rendering rather than by a physical barcode scanner.

## Conclusion

The original image works locally across the API, batch processing, keyless website mode, Docker health/security configuration, and the Web UI. The Calendar fix was rebuilt locally and retested successfully across timed and all-day Web UI, JSON, multipart, and batch flows. No remaining affected-sector defect was found.
