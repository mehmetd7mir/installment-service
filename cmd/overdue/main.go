// overdue marks late installments as overdue and exits.
// It runs as a k8s CronJob, separate from the API.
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

	// give up after 30 seconds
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
		os.Exit(1) // non-zero exit = failed Job
	}
	slog.Info("overdue job finished", "marked_overdue", changed)
}
