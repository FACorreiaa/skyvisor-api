package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/FACorreiaa/skyvisor-api/internal/accounts"
	"github.com/FACorreiaa/skyvisor-api/internal/assistant"
	"github.com/FACorreiaa/skyvisor-api/internal/auth"
	"github.com/FACorreiaa/skyvisor-api/internal/aviation"
	"github.com/FACorreiaa/skyvisor-api/internal/config"
	"github.com/FACorreiaa/skyvisor-api/internal/httpapi"
	"github.com/FACorreiaa/skyvisor-api/internal/trips"
	"github.com/jackc/pgx/v5/pgxpool"
)

func run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	poolConfig.MaxConns = 10
	poolConfig.MinIdleConns = 2
	poolConfig.MaxConnLifetime = 30 * time.Minute
	poolConfig.MaxConnIdleTime = 5 * time.Minute
	poolConfig.HealthCheckPeriod = time.Minute

	startupCtx, startupCancel := context.WithTimeout(ctx, 15*time.Second)
	defer startupCancel()
	pool, err := pgxpool.NewWithConfig(startupCtx, poolConfig)
	if err != nil {
		return fmt.Errorf("create PostgreSQL pool: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(startupCtx); err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}

	identity, err := auth.NewOIDCVerifier(ctx, cfg.OIDCIssuerURL, cfg.OIDCAudience)
	if err != nil {
		return err
	}

	var ai assistant.Service
	var importer assistant.Importer
	switch cfg.AssistantProvider {
	case "gemini":
		gemini, err := assistant.NewGemini(startupCtx, cfg.GoogleAPIKey, cfg.AssistantModel)
		if err != nil {
			return fmt.Errorf("initialize assistant: %w", err)
		}
		ai, importer = gemini, gemini
	case "openrouter":
		openRouter, err := assistant.NewOpenAICompatible(cfg.OpenRouterBaseURL, cfg.OpenRouterAPIKey, cfg.AssistantModel)
		if err != nil {
			return fmt.Errorf("initialize assistant: %w", err)
		}
		ai, importer = openRouter, openRouter
	default:
		slog.Warn("no assistant provider configured; assistant and itinerary import are disabled")
	}

	handler := httpapi.New(httpapi.Dependencies{
		Auth:      identity,
		Accounts:  accounts.NewPostgresStore(pool),
		Trips:     trips.NewPostgresStore(pool),
		Flights:   aviation.New(cfg.AviationstackKey),
		Assistant: ai,
		Importer:  importer,
		Ready:     pool.Ping,
	})
	server := &http.Server{
		Addr:              cfg.Address,
		Handler:           handler,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		MaxHeaderBytes:    1 << 20,
		BaseContext: func(net.Listener) context.Context {
			return ctx
		},
	}

	serverErrors := make(chan error, 1)
	go func() {
		slog.Info("skyvisor api listening", "address", cfg.Address)
		if serveErr := server.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			serverErrors <- serveErr
		}
	}()

	select {
	case <-ctx.Done():
	case err := <-serverErrors:
		return fmt.Errorf("serve API: %w", err)
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown API: %w", err)
	}
	return nil
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx); err != nil {
		slog.Error("API stopped", "error", err)
		os.Exit(1)
	}
}
