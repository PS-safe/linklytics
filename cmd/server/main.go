// Command server runs the Linklytics auth + redirect + link API.
//
// Config (env):
//
//	DATABASE_URL   optional; Neon Postgres DSN (postgres stores land at the deploy step)
//	PORT           default 8080
//	SLUG_LEN       default 7
//	COOKIE_SECURE  "true" behind HTTPS (prod); default false for local dev
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	authmem "github.com/PS-safe/auth/memory"
	"github.com/PS-safe/linklytics/internal/api"
	"github.com/PS-safe/linklytics/internal/link"
	"github.com/PS-safe/shortlink/slug"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	slugLen := slug.DefaultLen
	if v := os.Getenv("SLUG_LEN"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			slugLen = n
		}
	}

	// Milestone 2 uses volatile in-memory stores. The Neon-backed Postgres
	// stores (links + auth) arrive with the deploy step.
	links := link.NewMemory()
	authStore := authmem.New()
	if os.Getenv("DATABASE_URL") != "" {
		logger.Warn("DATABASE_URL set, but postgres stores are not wired yet (milestone 2); using in-memory")
	}

	app := api.New(api.Config{
		Links:        links,
		Auth:         authStore,
		Logger:       logger,
		SlugLen:      slugLen,
		CookieSecure: os.Getenv("COOKIE_SECURE") == "true",
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           app.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		logger.Info("shutdown signal received")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}
		app.Wait() // drain in-flight click writes before exiting
		return nil
	}
}
