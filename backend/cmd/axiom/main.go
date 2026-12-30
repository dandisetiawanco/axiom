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

	"axiom.ngoprek.digital/backend/internal/platform"
	"axiom.ngoprek.digital/backend/internal/server"
	"axiom.ngoprek.digital/backend/migrations"
)

func main() {
	cfg := platform.LoadConfig()
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	store, err := platform.OpenSQLite(cfg.DBPath(), migrations.FS)
	if err != nil {
		logger.Error("failed to initialize SQLite database", "error", err)
		os.Exit(1)
	}
	defer store.Close()

	app, err := server.NewApp(cfg, store, logger)
	if err != nil {
		logger.Error("failed to initialize AXIOM application", "error", err)
		os.Exit(1)
	}

	httpSrv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           app.Router(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("AXIOM Engineering Intelligence Studio listening",
			"url", "http://"+cfg.Addr(),
			"data_dir", cfg.DataDir,
			"vault_backend", app.Vault.KeySource(),
		)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		logger.Error("HTTP server stopped unexpectedly", "error", err)
		os.Exit(1)
	case sig := <-sigCh:
		logger.Info("graceful shutdown signal received", "signal", sig.String())
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpSrv.Shutdown(ctx); err != nil {
			logger.Error("graceful shutdown failed", "error", err)
		}
	}
}
