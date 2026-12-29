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

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mehmetd7mir/installment-service/internal/httpapi"
	"github.com/mehmetd7mir/installment-service/internal/store"
)

func main() {
	// Logs are JSON: tools like Loki can read them easily.
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	// 12-factor: settings live in environment variables, not in the code.
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// TODO(Mehmet) 1: read the database address from the environment.
	//   databaseURL := os.Getenv("DATABASE_URL")
	//   If it is empty, log an error and stop the program:
	//     slog.Error("DATABASE_URL is not set")
	//     os.Exit(1)
	//   Why stop? A service that cannot find its database must not pretend to work.

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		slog.Error("DATABASE_URL is not set")
		os.Exit(1)
	}

	// SIGINT (Ctrl+C) or SIGTERM (Kubernetes sends it when it stops a pod) cancels ctx.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// TODO(Mehmet) 2: create the connection pool.
	//   pool, err := pgxpool.New(ctx, databaseURL)
	//   if err != nil { log "invalid DATABASE_URL" with the error, os.Exit(1) }
	//   defer pool.Close()      <- closes all connections when main ends
	// Note: New does NOT connect yet. It connects with the first query. So the pod
	// starts even if the database is down, and /readyz tells the truth (503).
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		slog.Error("invalid DATABASE_URL", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	dbStore := store.New(pool)
	api := httpapi.New(dbStore)
	handler := api.Routes()
	// TODO(Mehmet) 3: build the handler from the 3 layers we wrote.
	//   store   := store.New(pool)        <- talks to Postgres
	//   api     := httpapi.New(store)     <- the handlers
	//   handler := api.Routes()           <- the router (with request logging)
	// (use another name than "store", it is also the package name)

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second, // protects against slow or bad clients
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// The server runs in its own goroutine (a light thread), so main can wait for the signal.
	go func() {
		slog.Info("server starting", "port", port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server failed", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done() // wait here until a signal comes
	slog.Info("shutting down")

	// Graceful shutdown: take no new requests, let running ones finish (max 10 seconds).
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown error", "err", err)
		os.Exit(1)
	}
	slog.Info("bye")
}
