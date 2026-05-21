// Command server runs the Linklytics auth + redirect + link API.
//
// Config (env):
//
//	DATABASE_URL   optional; Neon Postgres DSN. If set, uses Postgres (auto-migrated
//	               on boot); if unset, uses volatile in-memory stores.
//	PORT           default 8080
//	SLUG_LEN       default 7
//	COOKIE_SECURE  "true" behind HTTPS (prod); default false for local dev
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/PS-safe/auth"
	authmem "github.com/PS-safe/auth/memory"
	authpg "github.com/PS-safe/auth/postgres"
	"github.com/PS-safe/linklytics/internal/api"
	"github.com/PS-safe/linklytics/internal/link"
	"github.com/PS-safe/linklytics/internal/migrate"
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

	links, authStore, closeDB, err := openStores(logger)
	if err != nil {
		return err
	}
	defer closeDB()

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

// openStores returns Postgres-backed stores when DATABASE_URL is set (pinging and
// auto-migrating first, so a bad DSN fails the boot loudly), else in-memory ones.
// The returned closeDB releases the shared pool.
func openStores(logger *slog.Logger) (link.Store, auth.Store, func(), error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		logger.Warn("DATABASE_URL not set; using in-memory stores (data is volatile)")
		return link.NewMemory(), authmem.New(), func() {}, nil
	}

	pool, err := link.Open(context.Background(), dsn)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("open db: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, nil, nil, fmt.Errorf("ping db: %w", err)
	}
	if err := migrate.Apply(ctx, pool); err != nil {
		pool.Close()
		return nil, nil, nil, fmt.Errorf("apply schema: %w", err)
	}
	logger.Info("using postgres stores")
	return link.NewPostgres(pool), authpg.New(pool), pool.Close, nil
}
