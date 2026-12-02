package config

import (
	"strings"
	"testing"
	"time"
)

func TestListenAddressFromEnv(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "port only", value: "8080", want: ":8080"},
		{name: "host port", value: "127.0.0.1:8080", want: "127.0.0.1:8080"},
		{name: "colon port", value: ":80", want: ":80"},
		{name: "empty defaults", value: "", want: ":8080"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("LISTEN_ADDRESS", test.value)
			got, err := listenAddressFromEnv("LISTEN_ADDRESS", ":8080")
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestBoolFromEnv(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		fallback bool
		want     bool
	}{
		{name: "true", value: "true", fallback: false, want: true},
		{name: "false", value: "false", fallback: true, want: false},
		{name: "empty", value: "", fallback: true, want: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("COPYRIGHT_ENABLED", test.value)
			got, err := boolFromEnv("COPYRIGHT_ENABLED", test.fallback)
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("got %t, want %t", got, test.want)
			}
		})
	}
}

func TestBoolFromEnvRejectsInvalidValue(t *testing.T) {
	t.Setenv("COPYRIGHT_ENABLED", "sometimes")
	if _, err := boolFromEnv("COPYRIGHT_ENABLED", true); err == nil {
		t.Fatal("expected invalid boolean to be rejected")
	}
}

func TestLoadAPIKeyConfiguration(t *testing.T) {
	t.Run("disabled website key still requires configured key", func(t *testing.T) {
		t.Setenv("API_KEY_ENABLED", "false")
		t.Setenv("API_KEY", "")
		if _, err := Load(); err == nil {
			t.Fatal("expected missing API key to be rejected")
		}
	})

	t.Run("disabled website key accepts server key", func(t *testing.T) {
		t.Setenv("API_KEY_ENABLED", "false")
		t.Setenv("API_KEY", "A7vP9xL2mN4kR8qT6sW1zC5hY3bF0dGJ")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.APIKeyEnabled {
			t.Fatal("website API key entry should be disabled")
		}
	})

	t.Run("enabled requires key", func(t *testing.T) {
		t.Setenv("API_KEY_ENABLED", "true")
		t.Setenv("API_KEY", "")
		if _, err := Load(); err == nil {
			t.Fatal("expected missing API key to be rejected")
		}
	})

	t.Run("enabled rejects short key", func(t *testing.T) {
		t.Setenv("API_KEY_ENABLED", "true")
		t.Setenv("API_KEY", "short")
		if _, err := Load(); err == nil {
			t.Fatal("expected short API key to be rejected")
		}
	})

	t.Run("rejects placeholder key", func(t *testing.T) {
		t.Setenv("API_KEY_ENABLED", "true")
		t.Setenv("API_KEY", "replace-with-a-cryptographically-random-key")
		if _, err := Load(); err == nil {
			t.Fatal("expected placeholder API key to be rejected")
		}
	})

	t.Run("rejects low-entropy key", func(t *testing.T) {
		t.Setenv("API_KEY_ENABLED", "true")
		t.Setenv("API_KEY", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
		if _, err := Load(); err == nil {
			t.Fatal("expected low-entropy API key to be rejected")
		}
	})

	t.Run("rejects oversized key", func(t *testing.T) {
		t.Setenv("API_KEY_ENABLED", "true")
		t.Setenv("API_KEY", strings.Repeat("A1b2C3d4E5f6G7h8", 65))
		if _, err := Load(); err == nil {
			t.Fatal("expected oversized API key to be rejected")
		}
	})
}

func TestLoadRateLimitConfiguration(t *testing.T) {
	t.Setenv("API_KEY_ENABLED", "false")
	t.Setenv("API_KEY", "A7vP9xL2mN4kR8qT6sW1zC5hY3bF0dGJ")
	t.Run("defaults", func(t *testing.T) {
		t.Setenv("RATE_LIMIT_ENABLED", "")
		t.Setenv("RATE_LIMIT_REQUESTS", "")
		t.Setenv("RATE_LIMIT_WINDOW", "")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if !cfg.RateLimitEnabled {
			t.Fatal("rate limit should be enabled by default")
		}
		if cfg.RateLimitRequests != 60 {
			t.Fatalf("got %d requests, want 60", cfg.RateLimitRequests)
		}
		if cfg.RateLimitWindow != time.Minute {
			t.Fatalf("got %s, want 1m", cfg.RateLimitWindow)
		}
	})

	t.Run("configured", func(t *testing.T) {
		t.Setenv("RATE_LIMIT_ENABLED", "false")
		t.Setenv("RATE_LIMIT_REQUESTS", "10")
		t.Setenv("RATE_LIMIT_WINDOW", "30s")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.RateLimitEnabled {
			t.Fatal("rate limit should be disabled")
		}
		if cfg.RateLimitRequests != 10 {
			t.Fatalf("got %d requests, want 10", cfg.RateLimitRequests)
		}
		if cfg.RateLimitWindow != 30*time.Second {
			t.Fatalf("got %s, want 30s", cfg.RateLimitWindow)
		}
	})

	t.Run("rejects non-positive request limit", func(t *testing.T) {
		t.Setenv("RATE_LIMIT_REQUESTS", "0")
		if _, err := Load(); err == nil {
			t.Fatal("expected zero rate limit to be rejected")
		}
	})

	t.Run("rejects invalid window", func(t *testing.T) {
		t.Setenv("RATE_LIMIT_WINDOW", "not-a-duration")
		if _, err := Load(); err == nil {
			t.Fatal("expected invalid rate-limit window to be rejected")
		}
	})
}

func TestLoadBatchMaxItems(t *testing.T) {
	t.Setenv("API_KEY_ENABLED", "false")
	t.Setenv("API_KEY", "A7vP9xL2mN4kR8qT6sW1zC5hY3bF0dGJ")

	t.Run("default", func(t *testing.T) {
		t.Setenv("BATCH_MAX_ITEMS", "")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.BatchMaxItems != 100 {
			t.Fatalf("got %d, want 100", cfg.BatchMaxItems)
		}
	})

	t.Run("configured", func(t *testing.T) {
		t.Setenv("BATCH_MAX_ITEMS", "250")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.BatchMaxItems != 250 {
			t.Fatalf("got %d, want 250", cfg.BatchMaxItems)
		}
	})

	t.Run("rejects zero", func(t *testing.T) {
		t.Setenv("BATCH_MAX_ITEMS", "0")
		if _, err := Load(); err == nil {
			t.Fatal("expected zero batch limit to be rejected")
		}
	})

	t.Run("rejects excessive limit", func(t *testing.T) {
		t.Setenv("BATCH_MAX_ITEMS", "1001")
		if _, err := Load(); err == nil {
			t.Fatal("expected batch limit above 1000 to be rejected")
		}
	})
}

func TestLoadWebsiteLogoPath(t *testing.T) {
	t.Setenv("API_KEY_ENABLED", "false")
	t.Setenv("API_KEY", "A7vP9xL2mN4kR8qT6sW1zC5hY3bF0dGJ")

	t.Run("default", func(t *testing.T) {
		t.Setenv("WEBSITE_LOGO_PATH", "")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.WebsiteLogoPath != "" {
			t.Fatalf("got %q, want no website logo path", cfg.WebsiteLogoPath)
		}
	})

	t.Run("configured", func(t *testing.T) {
		t.Setenv("WEBSITE_LOGO_PATH", "/app/assets/custom-logo.png")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.WebsiteLogoPath != "/app/assets/custom-logo.png" {
			t.Fatalf("got %q, want configured website logo path", cfg.WebsiteLogoPath)
		}
	})
}

func TestListenAddressFromEnvRejectsInvalidValues(t *testing.T) {
	for _, value := range []string{"0", "65536", "localhost", "localhost:not-a-port", "127.0.0.1:"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("LISTEN_ADDRESS", value)
			if _, err := listenAddressFromEnv("LISTEN_ADDRESS", ":8080"); err == nil {
				t.Fatalf("expected %q to be rejected", value)
			}
		})
	}
}

func TestTrustedProxyCIDRsFromEnv(t *testing.T) {
	t.Setenv("TRUSTED_PROXY_CIDRS", "10.0.0.0/8,192.0.2.10")
	cidrs, err := trustedProxyCIDRsFromEnv("TRUSTED_PROXY_CIDRS")
	if err != nil {
		t.Fatal(err)
	}
	if len(cidrs) != 2 {
		t.Fatalf("got %d CIDRs, want 2", len(cidrs))
	}

	t.Setenv("TRUSTED_PROXY_CIDRS", "0.0.0.0/0")
	if _, err := trustedProxyCIDRsFromEnv("TRUSTED_PROXY_CIDRS"); err == nil {
		t.Fatal("expected all-address proxy trust to be rejected")
	}

	t.Setenv("TRUSTED_PROXY_CIDRS", "not-a-cidr")
	if _, err := trustedProxyCIDRsFromEnv("TRUSTED_PROXY_CIDRS"); err == nil {
		t.Fatal("expected invalid proxy CIDR to be rejected")
	}
}
