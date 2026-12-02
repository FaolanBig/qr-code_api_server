package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Address           string
	APIKey            string
	APIKeyEnabled     bool
	TrustedProxyCIDRs []string
	FallbackLogoPath  string
	WebsiteLogoPath   string
	LogoMaxBytes      int
	OpenAPIPath       string
	CopyrightText     string
	CopyrightEnabled  bool
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	ShutdownTimeout   time.Duration
	RateLimitEnabled  bool
	RateLimitRequests int
	RateLimitWindow   time.Duration
	BatchMaxItems     int
}

func Load() (Config, error) {
	apiKeyEnabled, err := boolFromEnv("API_KEY_ENABLED", true)
	if err != nil {
		return Config{}, err
	}

	apiKey := strings.TrimSpace(os.Getenv("API_KEY"))
	if apiKey == "" {
		return Config{}, fmt.Errorf("API_KEY is required")
	}
	if err := validateAPIKey(apiKey); err != nil {
		return Config{}, err
	}

	readTimeout, err := durationFromEnv("READ_TIMEOUT", 10*time.Second)
	if err != nil {
		return Config{}, err
	}
	writeTimeout, err := durationFromEnv("WRITE_TIMEOUT", 10*time.Second)
	if err != nil {
		return Config{}, err
	}
	idleTimeout, err := durationFromEnv("IDLE_TIMEOUT", 60*time.Second)
	if err != nil {
		return Config{}, err
	}
	shutdownTimeout, err := durationFromEnv("SHUTDOWN_TIMEOUT", 15*time.Second)
	if err != nil {
		return Config{}, err
	}

	address, err := listenAddressFromEnv("LISTEN_ADDRESS", ":8080")
	if err != nil {
		return Config{}, err
	}

	trustedProxyCIDRs, err := trustedProxyCIDRsFromEnv("TRUSTED_PROXY_CIDRS")
	if err != nil {
		return Config{}, err
	}

	fallbackLogoPath := strings.TrimSpace(os.Getenv("FALLBACK_LOGO_PATH"))
	if fallbackLogoPath == "" {
		fallbackLogoPath = "assets/fallback-logo.png"
	}
	websiteLogoPath := strings.TrimSpace(os.Getenv("WEBSITE_LOGO_PATH"))

	logoMaxBytes, err := intFromEnv("LOGO_MAX_BYTES", 1024*1024)
	if err != nil {
		return Config{}, err
	}
	if logoMaxBytes < 1024 || logoMaxBytes > 10*1024*1024 {
		return Config{}, fmt.Errorf("LOGO_MAX_BYTES must be between 1024 and 10485760")
	}

	openAPIPath := strings.TrimSpace(os.Getenv("OPENAPI_PATH"))
	if openAPIPath == "" {
		openAPIPath = "docs/openapi.yaml"
	}

	copyrightText := strings.TrimSpace(os.Getenv("COPYRIGHT_TEXT"))
	if copyrightText == "" {
		copyrightText = "2026 Carl Öttinger"
	}
	copyrightEnabled, err := boolFromEnv("COPYRIGHT_ENABLED", true)
	if err != nil {
		return Config{}, err
	}

	rateLimitEnabled, err := boolFromEnv("RATE_LIMIT_ENABLED", true)
	if err != nil {
		return Config{}, err
	}
	rateLimitRequests, err := intFromEnv("RATE_LIMIT_REQUESTS", 60)
	if err != nil {
		return Config{}, err
	}
	if rateLimitRequests < 1 {
		return Config{}, fmt.Errorf("RATE_LIMIT_REQUESTS must be greater than zero")
	}
	rateLimitWindow, err := durationFromEnv("RATE_LIMIT_WINDOW", time.Minute)
	if err != nil {
		return Config{}, err
	}

	batchMaxItems, err := intFromEnv("BATCH_MAX_ITEMS", 100)
	if err != nil {
		return Config{}, err
	}
	if batchMaxItems < 1 || batchMaxItems > 1000 {
		return Config{}, fmt.Errorf("BATCH_MAX_ITEMS must be between 1 and 1000")
	}

	return Config{
		Address: address, APIKey: apiKey, APIKeyEnabled: apiKeyEnabled,
		TrustedProxyCIDRs: trustedProxyCIDRs,
		FallbackLogoPath:  fallbackLogoPath, WebsiteLogoPath: websiteLogoPath,
		LogoMaxBytes: logoMaxBytes, OpenAPIPath: openAPIPath,
		CopyrightText: copyrightText, CopyrightEnabled: copyrightEnabled,
		ReadTimeout: readTimeout, WriteTimeout: writeTimeout,
		IdleTimeout: idleTimeout, ShutdownTimeout: shutdownTimeout,
		RateLimitEnabled: rateLimitEnabled, RateLimitRequests: rateLimitRequests,
		RateLimitWindow: rateLimitWindow, BatchMaxItems: batchMaxItems,
	}, nil
}

func listenAddressFromEnv(name, fallback string) (string, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		value = fallback
	}

	if port, err := strconv.Atoi(value); err == nil {
		if port < 1 || port > 65535 {
			return "", fmt.Errorf("%s port must be between 1 and 65535", name)
		}
		return fmt.Sprintf(":%d", port), nil
	}

	_, port, err := net.SplitHostPort(value)
	if err != nil {
		return "", fmt.Errorf("%s must be a port or host:port address: %w", name, err)
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return "", fmt.Errorf("%s port must be a number between 1 and 65535", name)
	}
	return value, nil
}

func validateAPIKey(apiKey string) error {
	if len(apiKey) < 32 {
		return fmt.Errorf("API_KEY must be at least 32 characters")
	}
	if len(apiKey) > 1024 {
		return fmt.Errorf("API_KEY must not exceed 1024 characters")
	}

	lower := strings.ToLower(apiKey)
	for _, placeholder := range []string{
		"replace", "change-me", "changeme", "example",
		"placeholder", "secret", "test-api-key", "admin",
		"password", "default", "123456",
	} {
		if strings.Contains(lower, placeholder) {
			return fmt.Errorf("API_KEY appears to be a placeholder or weak value")
		}
	}

	distinct := make(map[rune]struct{})
	for _, char := range apiKey {
		distinct[char] = struct{}{}
	}
	if len(distinct) < 8 {
		return fmt.Errorf("API_KEY appears to be a weak value")
	}
	return nil
}

func trustedProxyCIDRsFromEnv(name string) ([]string, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return nil, nil
	}

	cidrs := make([]string, 0)
	seen := make(map[string]struct{})
	for _, raw := range strings.Split(value, ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}

		if ip := net.ParseIP(raw); ip != nil {
			bits := 128
			if ip.To4() != nil {
				ip = ip.To4()
				bits = 32
			}
			raw = fmt.Sprintf("%s/%d", ip.String(), bits)
		}

		ip, network, err := net.ParseCIDR(raw)
		if err != nil {
			return nil, fmt.Errorf("%s contains invalid CIDR %q: %w", name, raw, err)
		}
		ones, bits := network.Mask.Size()
		if ones == 0 {
			return nil, fmt.Errorf("%s must not trust all addresses", name)
		}
		if ip.To4() != nil && bits != 32 {
			return nil, fmt.Errorf("%s contains an invalid IPv4 CIDR %q", name, raw)
		}
		canonical := network.String()
		if _, ok := seen[canonical]; ok {
			continue
		}
		seen[canonical] = struct{}{}
		cidrs = append(cidrs, canonical)
	}
	if len(cidrs) == 0 {
		return nil, fmt.Errorf("%s must contain at least one CIDR", name)
	}
	return cidrs, nil
}

func durationFromEnv(name string, fallback time.Duration) (time.Duration, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be a duration: %w", name, err)
	}
	if parsed <= 0 {
		return 0, fmt.Errorf("%s must be greater than zero", name)
	}
	return parsed, nil
}

func boolFromEnv(name string, fallback bool) (bool, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean", name)
	}
	return parsed, nil
}

func intFromEnv(name string, fallback int) (int, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer", name)
	}
	return parsed, nil
}
