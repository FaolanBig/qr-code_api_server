package httpserver

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func testHandler() http.Handler {
	return New("test-api-key-123456", slog.New(slog.NewTextHandler(io.Discard, nil))).Handler()
}

func makeServerTestPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			img.Set(x, y, color.RGBA{R: 30, G: 74, B: 200, A: 255})
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestHostedWebsite(t *testing.T) {
	handler := testHandler()
	tests := []struct {
		path        string
		contentType string
		contains    string
	}{
		{"/", "text/html; charset=utf-8", "Big QR Studio"},
		{"/", "text/html; charset=utf-8", "API key (optional)"},
		{"/embed", "text/html; charset=utf-8", `data-embed="true"`},
		{"/?embed=1", "text/html; charset=utf-8", `data-embed="true"`},
		{"/app.css", "text/css; charset=utf-8", ".app-shell"},
		{"/app.css", "text/css; charset=utf-8", "[hidden]"},
		{"/app.css", "text/css; charset=utf-8", ".type-menu"},
		{"/app.js", "application/javascript; charset=utf-8", "async function generate"},
		{"/app.js", "application/javascript; charset=utf-8", "await qrPreview.decode()"},
		{"/app.js", "application/javascript; charset=utf-8", "window.isSecureContext"},
		{"/app.js", "application/javascript; charset=utf-8", "syncResponsiveTypeNav"},
		{"/app.js", "application/javascript; charset=utf-8", `qrPreview.addEventListener("click", copyQR)`},
		{"/app.js", "application/javascript; charset=utf-8", "if (batchMode)"},
		{"/app.js", "application/javascript; charset=utf-8", "Batch inputs changed — press Generate QR code"},
		{"/app.js", "application/javascript; charset=utf-8", "Use my current location"},
		{"/app.js", "application/javascript; charset=utf-8", "openstreetmap.org/export/embed.html"},
		{"/app.js", "application/javascript; charset=utf-8", "Ends must be after Starts"},
		{"/app.js", "application/javascript; charset=utf-8", "date.toISOString()"},
	}

	for _, test := range tests {
		request := httptest.NewRequest(http.MethodGet, test.path, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Errorf("%s returned %d", test.path, response.Code)
		}
		if got := response.Header().Get("Content-Type"); got != test.contentType {
			t.Errorf("%s content type got %q, want %q", test.path, got, test.contentType)
		}
		if !strings.Contains(response.Body.String(), test.contains) {
			t.Errorf("%s missing %q", test.path, test.contains)
		}
	}
}

func TestWebsiteAPIKeyVisibility(t *testing.T) {
	t.Run("enabled", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		response := httptest.NewRecorder()
		testHandler().ServeHTTP(response, request)

		body := response.Body.String()
		if !strings.Contains(body, `data-api-key-enabled="true"`) {
			t.Fatal("website should be configured with API key enabled")
		}
		if strings.Contains(body, `class="key-panel hidden"`) {
			t.Fatal("API key panel should be visible when API key authentication is enabled")
		}
	})

	t.Run("disabled", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		response := httptest.NewRecorder()
		New("test-api-key-123456", nil, WithWebsiteAPIKeyEnabled(false)).Handler().ServeHTTP(response, request)

		body := response.Body.String()
		if !strings.Contains(body, `data-api-key-enabled="false"`) {
			t.Fatal("website should be configured with API key disabled")
		}
		if !strings.Contains(body, `class="key-panel hidden"`) {
			t.Fatal("API key panel should be hidden when API key authentication is disabled")
		}
	})
}

func TestWebsiteCustomLogo(t *testing.T) {
	logo := makeServerTestPNG(t)
	handler := New("test-api-key-123456", nil, WithWebsiteLogo(logo)).Handler()

	indexRequest := httptest.NewRequest(http.MethodGet, "/", nil)
	indexResponse := httptest.NewRecorder()
	handler.ServeHTTP(indexResponse, indexRequest)

	indexBody := indexResponse.Body.String()
	if !strings.Contains(indexBody, `rel="icon" type="image/png" href="/site-logo.png"`) {
		t.Fatal("custom website logo should configure the browser tab favicon")
	}
	if !strings.Contains(indexBody, `class="brand-logo" src="/site-logo.png"`) {
		t.Fatal("custom website logo should replace the sidebar brand mark")
	}
	if strings.Contains(indexBody, `class="brand-mark"`) {
		t.Fatal("default brand mark should be hidden when a custom website logo is configured")
	}

	logoRequest := httptest.NewRequest(http.MethodGet, "/site-logo.png", nil)
	logoResponse := httptest.NewRecorder()
	handler.ServeHTTP(logoResponse, logoRequest)
	if logoResponse.Code != http.StatusOK {
		t.Fatalf("website logo got status %d, want 200", logoResponse.Code)
	}
	if got := logoResponse.Header().Get("Content-Type"); got != "image/png" {
		t.Fatalf("website logo content type got %q, want image/png", got)
	}
	if !bytes.Equal(logoResponse.Body.Bytes(), logo) {
		t.Fatal("served website logo does not match configured logo")
	}
}

func TestWebsiteCustomLogoDisabledByDefault(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()
	testHandler().ServeHTTP(response, request)

	body := response.Body.String()
	if strings.Contains(body, `rel="icon"`) {
		t.Fatal("default website should not configure a custom favicon")
	}
	if !strings.Contains(body, `class="brand-mark"`) {
		t.Fatal("default website should retain the built-in brand mark")
	}

	logoRequest := httptest.NewRequest(http.MethodGet, "/site-logo.png", nil)
	logoResponse := httptest.NewRecorder()
	testHandler().ServeHTTP(logoResponse, logoRequest)
	if logoResponse.Code != http.StatusNotFound {
		t.Fatalf("unconfigured website logo got status %d, want 404", logoResponse.Code)
	}
}

func TestWebsiteKeylessModeKeepsBareAPIProtected(t *testing.T) {
	server := New("test-api-key-123456", nil, WithWebsiteAPIKeyEnabled(false))
	handler := server.Handler()

	bareRequest := httptest.NewRequest(http.MethodPost, "/api/v1/qr/url", strings.NewReader(`{"url":"https://example.com"}`))
	bareRequest.Header.Set("Content-Type", "application/json")
	bareResponse := httptest.NewRecorder()
	handler.ServeHTTP(bareResponse, bareRequest)
	if bareResponse.Code != http.StatusUnauthorized {
		t.Fatalf("bare API got status %d, want 401", bareResponse.Code)
	}

	bareRequest = httptest.NewRequest(http.MethodPost, "/api/v1/qr/url", strings.NewReader(`{"url":"https://example.com"}`))
	bareRequest.Header.Set("Content-Type", "application/json")
	bareRequest.Header.Set("X-API-Key", "test-api-key-123456")
	bareResponse = httptest.NewRecorder()
	handler.ServeHTTP(bareResponse, bareRequest)
	if bareResponse.Code != http.StatusOK {
		t.Fatalf("valid bare API key got status %d", bareResponse.Code)
	}

	websiteRequest := httptest.NewRequest(http.MethodPost, "/website/api/v1/qr/url", strings.NewReader(`{"url":"https://example.com"}`))
	websiteRequest.Header.Set("Content-Type", "application/json")
	websiteResponse := httptest.NewRecorder()
	handler.ServeHTTP(websiteResponse, websiteRequest)
	if websiteResponse.Code != http.StatusOK {
		t.Fatalf("website proxy got status %d: %s", websiteResponse.Code, websiteResponse.Body.String())
	}
}

func TestAPIKeyIsNotPersisted(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/app.js", nil)
	response := httptest.NewRecorder()
	testHandler().ServeHTTP(response, request)

	if strings.Contains(response.Body.String(), "sessionStorage") {
		t.Fatal("API key must not be stored in browser session storage")
	}
}

func TestSecurityHeaders(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()
	testHandler().ServeHTTP(response, request)

	if got := response.Header().Get("Permissions-Policy"); !strings.Contains(got, "camera=()") || !strings.Contains(got, "clipboard-write=(self)") {
		t.Fatalf("unexpected Permissions-Policy: %q", got)
	}
	if got := response.Header().Get("Content-Security-Policy"); !strings.Contains(got, "img-src 'self' data: blob:") {
		t.Fatalf("unexpected Content-Security-Policy: %q", got)
	}
	if got := response.Header().Get("Content-Security-Policy"); !strings.Contains(got, "frame-ancestors 'none'") {
		t.Fatalf("hosted root should deny framing by default: %q", got)
	}
	if got := response.Header().Get("Content-Security-Policy"); !strings.Contains(got, "frame-src 'self' https://www.openstreetmap.org https://openstreetmap.org") {
		t.Fatalf("map preview should be allowed by CSP: %q", got)
	}
	if got := response.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("hosted root should set X-Frame-Options DENY: %q", got)
	}
	if got := response.Header().Get("Strict-Transport-Security"); got == "" {
		t.Fatal("Strict-Transport-Security should be set")
	}
}

func TestEmbedRouteAllowsFraming(t *testing.T) {
	for _, path := range []string{"/embed", "/?embed=1", "/?embed=true"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		response := httptest.NewRecorder()
		testHandler().ServeHTTP(response, request)
		if got := response.Header().Get("Content-Security-Policy"); !strings.Contains(got, "frame-ancestors *") {
			t.Errorf("%s should allow iframe embedding: %q", path, got)
		}
		if got := response.Header().Get("X-Frame-Options"); got != "" {
			t.Errorf("%s should not set X-Frame-Options: %q", path, got)
		}
	}
}

func TestNonWebsiteRoutesRemainFramedDenied(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/v1", nil)
	response := httptest.NewRecorder()
	testHandler().ServeHTTP(response, request)

	if got := response.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("X-Frame-Options got %q, want DENY", got)
	}
	if got := response.Header().Get("Content-Security-Policy"); !strings.Contains(got, "frame-ancestors 'none'") {
		t.Fatalf("API route should remain framed denied: %q", got)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("API route Cache-Control got %q, want no-store", got)
	}
}

func TestRateLimitPerIP(t *testing.T) {
	server := New("test-api-key-123456", nil,
		WithAPIKeyEnabled(false),
		WithRateLimit(true, 2, time.Minute),
	)
	handler := server.Handler()

	for i := 0; i < 2; i++ {
		request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		request.RemoteAddr = "198.51.100.10:4321"
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("allowed request %d got status %d", i+1, response.Code)
		}
	}

	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	request.RemoteAddr = "198.51.100.10:4321"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusTooManyRequests {
		t.Fatalf("excess request got status %d, want %d", response.Code, http.StatusTooManyRequests)
	}
	if got := response.Header().Get("Retry-After"); got == "" {
		t.Fatal("429 response should include Retry-After")
	}
	if got := response.Header().Get("X-RateLimit-Limit"); got != "2" {
		t.Fatalf("X-RateLimit-Limit got %q, want 2", got)
	}
	if got := response.Header().Get("X-RateLimit-Remaining"); got != "0" {
		t.Fatalf("X-RateLimit-Remaining got %q, want 0", got)
	}
	if !strings.Contains(response.Body.String(), "rate limit exceeded") {
		t.Fatalf("unexpected 429 body: %s", response.Body.String())
	}

	otherIP := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	otherIP.RemoteAddr = "203.0.113.20:4321"
	otherResponse := httptest.NewRecorder()
	handler.ServeHTTP(otherResponse, otherIP)
	if otherResponse.Code != http.StatusOK {
		t.Fatalf("different IP got status %d, want %d", otherResponse.Code, http.StatusOK)
	}
}

func TestRateLimitWindowReset(t *testing.T) {
	now := time.Unix(1700000000, 0)
	server := New("test-api-key-123456", nil,
		WithAPIKeyEnabled(false),
		WithRateLimit(true, 1, time.Minute),
	)
	server.rateLimiter.now = func() time.Time { return now }
	handler := server.Handler()

	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	request.RemoteAddr = "198.51.100.10:4321"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("first request got status %d", response.Code)
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusTooManyRequests {
		t.Fatalf("second request got status %d", response.Code)
	}

	now = now.Add(time.Minute)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("request after window reset got status %d", response.Code)
	}
}

func TestRateLimitCanBeDisabled(t *testing.T) {
	server := New("test-api-key-123456", nil,
		WithAPIKeyEnabled(false),
		WithRateLimit(false, 1, time.Second),
	)
	handler := server.Handler()

	for i := 0; i < 3; i++ {
		request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		request.RemoteAddr = "198.51.100.10:4321"
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("request %d got status %d while rate limit was disabled", i+1, response.Code)
		}
	}
}

func TestUntrustedProxyHeadersAreIgnored(t *testing.T) {
	server := New("test-api-key-123456", nil,
		WithAPIKeyEnabled(false),
		WithTrustedProxyCIDRs([]string{"10.0.0.0/8"}),
		WithRateLimit(true, 1, time.Minute),
	)
	handler := server.Handler()

	for index, realIP := range []string{"198.51.100.10", "203.0.113.20"} {
		request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		request.RemoteAddr = "192.0.2.10:4321"
		request.Header.Set("X-Real-IP", realIP)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if index == 0 && response.Code != http.StatusOK {
			t.Fatalf("first request got status %d", response.Code)
		}
		if index == 1 && response.Code != http.StatusTooManyRequests {
			t.Fatalf("spoofed proxy header should not change rate-limit identity: got status %d", response.Code)
		}
	}
}

func TestTrustedProxyHeadersControlRateLimitIdentity(t *testing.T) {
	server := New("test-api-key-123456", nil,
		WithAPIKeyEnabled(false),
		WithTrustedProxyCIDRs([]string{"10.0.0.0/8"}),
		WithRateLimit(true, 1, time.Minute),
	)
	handler := server.Handler()

	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	request.RemoteAddr = "10.1.2.3:4321"
	request.Header.Set("X-Real-IP", "198.51.100.10")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("first trusted-proxy request got status %d", response.Code)
	}

	request = httptest.NewRequest(http.MethodGet, "/healthz", nil)
	request.RemoteAddr = "10.1.2.3:4321"
	request.Header.Set("X-Real-IP", "203.0.113.20")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("different trusted-proxy client should get a separate limit: status %d", response.Code)
	}

	request = httptest.NewRequest(http.MethodGet, "/healthz", nil)
	request.RemoteAddr = "10.1.2.3:4321"
	request.Header.Set("X-Real-IP", "198.51.100.10")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusTooManyRequests {
		t.Fatalf("same trusted-proxy client should be rate limited: status %d", response.Code)
	}
}

func TestCopyrightFooter(t *testing.T) {
	t.Run("enabled", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		response := httptest.NewRecorder()
		New("test-api-key-123456", nil, WithCopyright("2026 Carl Öttinger", true)).Handler().ServeHTTP(response, request)
		if !strings.Contains(response.Body.String(), `class="site-footer"`) {
			t.Fatal("copyright footer is missing")
		}
		if !strings.Contains(response.Body.String(), "Copyright © 2026 Carl Öttinger") {
			t.Fatal("configured copyright text is missing")
		}
		if !strings.Contains(response.Body.String(), "https://github.com/FaolanBig/qr-code_api_server") {
			t.Fatal("GitHub repository link is missing")
		}
		if !strings.Contains(response.Body.String(), "AGPL-3.0 license") {
			t.Fatal("license notice is missing")
		}
	})

	t.Run("disabled", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		response := httptest.NewRecorder()
		New("test-api-key-123456", nil, WithCopyright("2026 Carl Öttinger", false)).Handler().ServeHTTP(response, request)
		if strings.Contains(response.Body.String(), "site-footer") || strings.Contains(response.Body.String(), "2026 Carl Öttinger") {
			t.Fatal("copyright footer should be omitted when disabled")
		}
	})
}

func TestOpenAPIEndpoint(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/openapi.yaml", nil)
	response := httptest.NewRecorder()
	New("test-api-key-123456", nil, WithOpenAPISpec([]byte("openapi: 3.1.0\n"))).Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("got status %d", response.Code)
	}
	if response.Header().Get("Content-Type") != "application/yaml; charset=utf-8" {
		t.Fatalf("unexpected content type: %s", response.Header().Get("Content-Type"))
	}
	if !strings.Contains(response.Body.String(), "openapi: 3.1.0") {
		t.Fatalf("unexpected OpenAPI body: %s", response.Body.String())
	}
}

func TestHealthAndReadinessArePublic(t *testing.T) {
	handler := testHandler()
	for _, path := range []string{"/healthz", "/readyz"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Errorf("%s returned %d", path, response.Code)
		}
	}
}

func TestWebsiteModeDoesNotDisableBareAPIKey(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/v1/", nil)
	request.Header.Set("X-API-Key", "test-api-key-123456")
	response := httptest.NewRecorder()
	New("test-api-key-123456", nil, WithWebsiteAPIKeyEnabled(false)).Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("got status %d, want 200", response.Code)
	}
}

func TestAPIKeyRequired(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/v1/", nil)
	response := httptest.NewRecorder()
	testHandler().ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("got status %d, want 401", response.Code)
	}
}

func TestConstantTimeAPIKeyMatch(t *testing.T) {
	for _, test := range []struct {
		name       string
		candidate  string
		configured string
		want       bool
	}{
		{name: "exact match", candidate: "A7vP9xL2mN4kR8qT6sW1zC5hY3bF0dGJ", configured: "A7vP9xL2mN4kR8qT6sW1zC5hY3bF0dGJ", want: true},
		{name: "different key", candidate: "A7vP9xL2mN4kR8qT6sW1zC5hY3bF0dGX", configured: "A7vP9xL2mN4kR8qT6sW1zC5hY3bF0dGJ", want: false},
		{name: "empty candidate", candidate: "", configured: "A7vP9xL2mN4kR8qT6sW1zC5hY3bF0dGJ", want: false},
		{name: "oversized candidate", candidate: strings.Repeat("A", maxAPIKeyBytes+1), configured: "A7vP9xL2mN4kR8qT6sW1zC5hY3bF0dGJ", want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := constantTimeAPIKeyMatch(test.candidate, test.configured); got != test.want {
				t.Fatalf("constantTimeAPIKeyMatch() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestAPIIndexVersion(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/v1/", nil)
	request.Header.Set("X-API-Key", "test-api-key-123456")
	response := httptest.NewRecorder()
	testHandler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("got status %d: %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"version":"v2.5.0-hardened-rc"`) {
		t.Fatalf("unexpected API index: %s", response.Body.String())
	}
}

func TestBatchURLEndpointJSON(t *testing.T) {
	body := `{"values":"https://example.com/one\nhttps://example.com/two","size":256,"recovery":"medium"}`
	request := httptest.NewRequest(http.MethodPost, "/api/v1/batch/url", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-API-Key", "test-api-key-123456")
	response := httptest.NewRecorder()
	testHandler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("got status %d: %s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); got != "application/zip" {
		t.Fatalf("got content type %q, want application/zip", got)
	}
	if !strings.Contains(response.Header().Get("Content-Disposition"), "qr-batch-url-") {
		t.Fatalf("unexpected content disposition: %s", response.Header().Get("Content-Disposition"))
	}
}

func TestBatchMaxItems(t *testing.T) {
	var lines []string
	for index := 0; index < 4; index++ {
		lines = append(lines, "https://example.com/"+strconv.Itoa(index))
	}
	body, _ := json.Marshal(map[string]any{"values": strings.Join(lines, "\n")})
	server := New("test-api-key-123456", nil, WithBatchMaxItems(3))
	request := httptest.NewRequest(http.MethodPost, "/api/v1/batch/url", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-API-Key", "test-api-key-123456")
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("got status %d, want 400", response.Code)
	}
	if !strings.Contains(response.Body.String(), "maximum is 3") {
		t.Fatalf("unexpected response: %s", response.Body.String())
	}
}

func TestURLEndpoint(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/qr/url", strings.NewReader(`{"url":"https://example.com","size":256,"recovery":"high"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-API-Key", "test-api-key-123456")
	response := httptest.NewRecorder()
	testHandler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("got status %d: %s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	for _, expected := range []string{"\"format\":\"png\"", "\"png_base64\"", "\"data_uri\"", "data:image/png;base64"} {
		if !strings.Contains(body, expected) {
			t.Errorf("response missing %q", expected)
		}
	}
}

func TestCalendarEndpointValidation(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantText   string
	}{
		{
			name:       "valid RFC3339 range",
			body:       `{"title":"Review","start":"2026-12-01T09:30:00Z","end":"2026-12-01T10:30:00Z","size":256,"recovery":"medium"}`,
			wantStatus: http.StatusOK,
			wantText:   "data:image/png;base64",
		},
		{
			name:       "end before start",
			body:       `{"title":"Review","start":"2026-12-01T10:30:00Z","end":"2026-12-01T09:30:00Z"}`,
			wantStatus: http.StatusBadRequest,
			wantText:   "end must be after start",
		},
		{
			name:       "end equal to start",
			body:       `{"title":"Review","start":"2026-12-01T10:30:00Z","end":"2026-12-01T10:30:00Z"}`,
			wantStatus: http.StatusBadRequest,
			wantText:   "end must be after start",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/api/v1/qr/calendar", strings.NewReader(test.body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("X-API-Key", "test-api-key-123456")
			response := httptest.NewRecorder()
			testHandler().ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("got status %d, want %d: %s", response.Code, test.wantStatus, response.Body.String())
			}
			if !strings.Contains(response.Body.String(), test.wantText) {
				t.Fatalf("response missing %q: %s", test.wantText, response.Body.String())
			}
		})
	}
}

func TestLogoBase64(t *testing.T) {
	logo := makeServerTestPNG(t)
	body := `{"url":"https://example.com","show_logo":true,"logo_png_base64":"` + base64.StdEncoding.EncodeToString(logo) + `"}`
	request := httptest.NewRequest(http.MethodPost, "/api/v1/qr/url", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-API-Key", "test-api-key-123456")
	response := httptest.NewRecorder()
	New("test-api-key-123456", nil, WithFallbackLogo(makeServerTestPNG(t)), WithLogoMaxBytes(1024*1024)).Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("got status %d: %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"logo_included":true`) || !strings.Contains(response.Body.String(), `"logo_source":"custom"`) {
		t.Fatalf("missing logo metadata: %s", response.Body.String())
	}
}

func TestFallbackLogo(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/qr/text", strings.NewReader(`{"text":"Hello","show_logo":true}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-API-Key", "test-api-key-123456")
	response := httptest.NewRecorder()
	New("test-api-key-123456", nil, WithFallbackLogo(makeServerTestPNG(t))).Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("got status %d: %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"logo_source":"fallback"`) {
		t.Fatalf("missing fallback logo metadata: %s", response.Body.String())
	}
}

func TestInvalidLogoBase64(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/qr/url", strings.NewReader(`{"url":"https://example.com","show_logo":true,"logo_png_base64":"bm90LXBuZw=="}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-API-Key", "test-api-key-123456")
	response := httptest.NewRecorder()
	New("test-api-key-123456", nil).Handler().ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("got status %d", response.Code)
	}
}

func TestMultipartLogo(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("url", "https://example.com"); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("show_logo", "true"); err != nil {
		t.Fatal(err)
	}
	part, err := writer.CreateFormFile("logo", "logo.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(makeServerTestPNG(t)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v1/qr/url", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("X-API-Key", "test-api-key-123456")
	response := httptest.NewRecorder()
	New("test-api-key-123456", nil).Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("got status %d: %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"logo_source":"custom"`) {
		t.Fatalf("missing multipart logo metadata: %s", response.Body.String())
	}
}

func TestInvalidPayloadAndUnknownField(t *testing.T) {
	for _, body := range []string{`{"url":"ftp://example.com"}`, `{"url":"https://example.com","unknown":true}`} {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/qr/url", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer test-api-key-123456")
		response := httptest.NewRecorder()
		testHandler().ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest {
			t.Errorf("got status %d for %s", response.Code, body)
		}
	}
}
