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

	"github.com/nkane/go-auth-example/internal/auth"
	"github.com/nkane/go-auth-example/internal/config"
	"github.com/nkane/go-auth-example/internal/server"
	"github.com/nkane/go-auth-example/internal/store"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	users, err := openWithRetry(ctx, cfg.DatabaseURL, log)
	if err != nil {
		return err
	}
	defer users.Close()

	sessions := auth.Setup(cfg)
	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           server.New(users, sessions, cfg.ClientURL, log).Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
	}

	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("listening", "addr", srv.Addr, "base_url", cfg.BaseURL)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// openWithRetry gives a freshly started Postgres container a few seconds to
// accept connections.
func openWithRetry(ctx context.Context, url string, log *slog.Logger) (*store.Postgres, error) {
	var err error
	for attempt := 1; attempt <= 10; attempt++ {
		var p *store.Postgres
		if p, err = store.Open(ctx, url); err == nil {
			return p, nil
		}
		log.Warn("database not ready", "attempt", attempt, "err", err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return nil, err
}
