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
	"github.com/FACorreiaa/skyvisor-api/internal/billing"
	"github.com/FACorreiaa/skyvisor-api/internal/config"
	"github.com/FACorreiaa/skyvisor-api/internal/devices"
	"github.com/FACorreiaa/skyvisor-api/internal/events"
	"github.com/FACorreiaa/skyvisor-api/internal/httpapi"
	"github.com/FACorreiaa/skyvisor-api/internal/notify"
	"github.com/FACorreiaa/skyvisor-api/internal/push"
	"github.com/FACorreiaa/skyvisor-api/internal/shares"
	"github.com/FACorreiaa/skyvisor-api/internal/trips"
	"github.com/FACorreiaa/skyvisor-api/internal/watches"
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

	hub := events.NewHub()
	flightSource := aviation.New(cfg.AviationstackKey)
	accountStore := accounts.NewPostgresStore(pool)
	watchStore := watches.NewPostgresStore(pool)
	deviceStore := devices.NewPostgresStore(pool)
	mailer := notify.New(notify.Config{
		Host:     cfg.SMTPHost,
		Port:     cfg.SMTPPort,
		Username: cfg.SMTPUsername,
		Password: cfg.SMTPPassword,
		From:     cfg.SMTPFrom,
	})
	billingService := billing.New(billing.Config{
		SecretKey:           cfg.StripeSecretKey,
		WebhookSecret:       cfg.StripeWebhookSecret,
		PriceID:             cfg.StripePriceID,
		SuccessURL:          cfg.StripeSuccessURL,
		CancelURL:           cfg.StripeCancelURL,
		PortalReturnURL:     cfg.StripePortalReturnURL,
		AllowPromotionCodes: cfg.StripeAllowPromoCodes,
		DevMode:             cfg.BillingDevMode,
	})
	if billingService.Configured() && billingService.LiveMode() {
		slog.Info("stripe live mode enabled")
	}

	var apnsPusher push.Pusher
	if apns, apnsErr := push.NewAPNS(push.Config{
		KeyPath:    cfg.APNSKeyPath,
		KeyPEM:     cfg.APNSKeyPEM,
		KeyID:      cfg.APNSKeyID,
		TeamID:     cfg.APNSTeamID,
		Topic:      cfg.APNSTopic,
		Production: cfg.APNSProduction,
	}); apnsErr == nil {
		apnsPusher = apns
		slog.Info("apns push enabled", "production", cfg.APNSProduction, "topic", cfg.APNSTopic)
	} else if !errors.Is(apnsErr, push.ErrNotConfigured) {
		return fmt.Errorf("initialize apns: %w", apnsErr)
	} else {
		slog.Warn("apns not configured; ios push alerts will log only")
	}
	pusher := push.MultiPusher{APNS: apnsPusher, Fallback: push.LogPusher{}}

	handler := httpapi.New(httpapi.Dependencies{
		Auth:      identity,
		Accounts:  accountStore,
		Trips:     trips.NewPostgresStore(pool),
		Watches:   watchStore,
		Shares:    shares.NewPostgresStore(pool),
		Devices:   deviceStore,
		Flights:   flightSource,
		Assistant: ai,
		Importer:  importer,
		Hub:       hub,
		Billing:   billingService,
		Mailer:    mailer,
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

	worker := &watches.Worker{
		Store:    watchStore,
		Accounts: accountStore,
		Devices:  deviceStore,
		Flights:  flightSource,
		Hub:      hub,
		Mailer:   mailer,
		Push:     pusher,
		Interval: cfg.WatchPollInterval,
	}
	go worker.Run(ctx)

	serverErrors := make(chan error, 1)
	go func() {
		slog.Info("skyvisor api listening",
			"address", cfg.Address,
			"billing_dev_mode", billingService.DevMode(),
			"stripe_configured", billingService.Configured(),
			"apns_configured", apnsPusher != nil && apnsPusher.Configured(),
		)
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
