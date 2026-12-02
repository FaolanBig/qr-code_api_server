package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/FaolanBig/qr-code_api_server/internal/config"
	"github.com/FaolanBig/qr-code_api_server/internal/httpserver"
	qr "github.com/FaolanBig/qr-code_api_server/internal/qrcode"
)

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
