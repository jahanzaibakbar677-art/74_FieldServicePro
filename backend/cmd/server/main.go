// Command server runs the FieldServicePro REST API.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/fieldservicepro/backend/internal/api"
	"github.com/fieldservicepro/backend/internal/auth"
	"github.com/fieldservicepro/backend/internal/config"
	"github.com/fieldservicepro/backend/internal/seed"
	"github.com/fieldservicepro/backend/internal/service"
	"github.com/fieldservicepro/backend/internal/store/memory"
	"github.com/fieldservicepro/backend/internal/store/postgres"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("server stopped with error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	repos, closeStore, err := openRepositories(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer closeStore()

	signer, err := auth.NewSigner(cfg.JWTSecret, cfg.TokenTTL)
	if err != nil {
		return err
	}
	hasher := auth.NewHasher(auth.DefaultIterations)
	svc := service.NewServices(repos, hasher, signer, time.Now)

	if cfg.SeedDemo {
		if err := seed.Run(ctx, repos, svc, hasher); err != nil {
			return err
		}
		logger.Info("demo data ready", "password_hint", "see README", "driver", cfg.StoreDriver)
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           api.NewRouter(svc, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", cfg.HTTPAddr, "store", cfg.StoreDriver)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		logger.Info("shutdown requested")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func openRepositories(ctx context.Context, cfg config.Config, logger *slog.Logger) (service.Repositories, func(), error) {
	if cfg.StoreDriver == "memory" {
		logger.Warn("using in-memory store; data is lost on restart")
		return memory.New().Repositories(), func() {}, nil
	}
	store, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return service.Repositories{}, func() {}, err
	}
	return store.Repositories(), func() { _ = store.Close() }, nil
}
