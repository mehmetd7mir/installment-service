// Command overdue runs ONCE: it marks late installments as "overdue" and exits.
// In Kubernetes a CronJob starts it every few minutes. It is a separate program
// (not a part of the API) so a slow job can never slow down the API.
package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mehmetd7mir/installment-service/internal/store"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		slog.Error("DATABASE_URL is not set")
		os.Exit(1)
	}

	// The whole job may take at most 30 seconds. After that the context is cancelled.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		slog.Error("invalid DATABASE_URL", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	changed, err := store.New(pool).MarkOverdue(ctx, time.Now().UTC())
	if err != nil {
		slog.Error("mark overdue failed", "err", err)
		os.Exit(1) // exit code 1 = the Job failed, Kubernetes will notice
	}
	slog.Info("overdue job finished", "marked_overdue", changed)
}
