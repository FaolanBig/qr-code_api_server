package config

import (
	"testing"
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
	t.Run("disabled allows missing key", func(t *testing.T) {
		t.Setenv("API_KEY_ENABLED", "false")
		t.Setenv("API_KEY", "")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.APIKeyEnabled {
			t.Fatal("API key should be disabled")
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
