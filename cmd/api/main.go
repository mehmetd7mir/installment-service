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
)

func main() {
	// Loglar JSON basılır: Kubernetes'te Loki/ELK gibi araçlar JSON'u kolay okur.
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	// 12-factor: ayar kodda değil, ortam değişkeninde (env) durur.
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Router: hangi URL + metot hangi fonksiyona gidecek.
	mux := http.NewServeMux()

	// Liveness: "süreç ayakta mı?" Kubernetes cevap gelmezse pod'u yeniden başlatır.
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// Readiness: "trafik alabilir misin?" Hayırsa Kubernetes bu pod'a istek yollamaz.
	// Şimdilik hep 200; Faz 6'da buraya DB ping'i eklenecek.
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second, // yavaş/kötü niyetli istemciye karşı
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// SIGINT (Ctrl+C) veya SIGTERM (Kubernetes pod'u durdururken yollar) gelince ctx iptal olur.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Sunucu ayrı bir goroutine'de (hafif thread) çalışır; main sinyali bekleyebilsin diye.
	go func() {
		slog.Info("server starting", "port", port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server failed", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done() // sinyal gelene kadar burada bekle
	slog.Info("shutting down")

	// Graceful shutdown: yeni istek alma, devam edenleri en fazla 10 sn içinde bitir.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown error", "err", err)
		os.Exit(1)
	}
	slog.Info("bye")
}

func unrelated() {}
