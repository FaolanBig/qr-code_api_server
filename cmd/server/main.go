package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/FaolanBig/qr-code_api_server/internal/config"
	"github.com/FaolanBig/qr-code_api_server/internal/httpserver"
	qr "github.com/FaolanBig/qr-code_api_server/internal/qrcode"
)

func healthcheckURL(address string) (string, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		address = ":8080"
	}

	if port, err := strconv.Atoi(address); err == nil {
		if port < 1 || port > 65535 {
			return "", fmt.Errorf("invalid listen port %d", port)
		}
		return fmt.Sprintf("http://127.0.0.1:%d/healthz", port), nil
	}

	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return "", fmt.Errorf("invalid listen address %q: %w", address, err)
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}

	return fmt.Sprintf("http://%s/healthz", net.JoinHostPort(host, port)), nil
}

func runHealthcheck(address string) error {
	probeURL, err := healthcheckURL(address)
	if err != nil {
		return err
	}

	client := &http.Client{Timeout: 2 * time.Second}
	response, err := client.Get(probeURL)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("health endpoint returned status %d", response.StatusCode)
	}
	return nil
}

func runHealthcheckMode() bool {
	if len(os.Args) != 2 || os.Args[1] != "--healthcheck" {
		return false
	}
	if err := runHealthcheck(os.Getenv("LISTEN_ADDRESS")); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
	return false
}

func readStartupFile(path string, maxBytes int) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, int64(maxBytes)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBytes {
		return nil, fmt.Errorf("file exceeds maximum size of %d bytes", maxBytes)
	}
	return data, nil
}

func main() {
	runHealthcheckMode()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("configuration error", "error", err)
		os.Exit(1)
	}

	fallbackLogo, err := readStartupFile(cfg.FallbackLogoPath, cfg.LogoMaxBytes)
	if err != nil {
		logger.Error("fallback logo could not be read", "path", cfg.FallbackLogoPath, "error", err)
		os.Exit(1)
	}
	if _, err := qr.ValidatePNGLogo(fallbackLogo, cfg.LogoMaxBytes); err != nil {
		logger.Error("fallback logo is invalid", "path", cfg.FallbackLogoPath, "error", err)
		os.Exit(1)
	}
	var websiteLogo []byte
	if cfg.WebsiteLogoPath != "" {
		websiteLogo, err = readStartupFile(cfg.WebsiteLogoPath, cfg.LogoMaxBytes)
		if err != nil {
			logger.Error("website logo could not be read", "path", cfg.WebsiteLogoPath, "error", err)
			os.Exit(1)
		}
		if _, err := qr.ValidatePNGLogo(websiteLogo, cfg.LogoMaxBytes); err != nil {
			logger.Error("website logo is invalid", "path", cfg.WebsiteLogoPath, "error", err)
			os.Exit(1)
		}
	}

	openAPISpec, err := readStartupFile(cfg.OpenAPIPath, 10*1024*1024)
	if err != nil {
		logger.Error("OpenAPI specification could not be read", "path", cfg.OpenAPIPath, "error", err)
		os.Exit(1)
	}

	server := &http.Server{
		Addr: cfg.Address,
		Handler: httpserver.New(
			cfg.APIKey,
			logger,
			httpserver.WithAPIKeyEnabled(true),
			httpserver.WithWebsiteAPIKeyEnabled(cfg.APIKeyEnabled),
			httpserver.WithTrustedProxyCIDRs(cfg.TrustedProxyCIDRs),
			httpserver.WithFallbackLogo(fallbackLogo),
			httpserver.WithWebsiteLogo(websiteLogo),
			httpserver.WithLogoMaxBytes(cfg.LogoMaxBytes),
			httpserver.WithBatchMaxItems(cfg.BatchMaxItems),
			httpserver.WithOpenAPISpec(openAPISpec),
			httpserver.WithCopyright(cfg.CopyrightText, cfg.CopyrightEnabled),
			httpserver.WithRateLimit(cfg.RateLimitEnabled, cfg.RateLimitRequests, cfg.RateLimitWindow),
		).Handler(),
		ReadTimeout:       cfg.ReadTimeout,
		ReadHeaderTimeout: cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		MaxHeaderBytes:    32 << 10,
	}

	shutdownSignal := make(chan os.Signal, 1)
	signal.Notify(shutdownSignal, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		logger.Info("QR code API listening", "address", cfg.Address)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server stopped unexpectedly", "error", err)
			os.Exit(1)
		}
	}()

	<-shutdownSignal
	ctx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
	}
	logger.Info("server stopped")
}
