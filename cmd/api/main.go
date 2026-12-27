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

	"buscaapi/internal/config"
	"buscaapi/internal/modules/busca"
	"buscaapi/internal/router"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(log)
	cfg := config.Carregar()

	if cfg.Busca.GoogleKey == "" {
		log.Warn("GOOGLE_PLACES_API_KEY vazia: as buscas vão responder 503")
	}
	if cfg.Busca.Prod && len(cfg.Busca.APIKeys) == 0 {
		log.Warn("APP_ENV=prod sem API_KEYS: /v1/buscar e /v1/lugar vão responder 503")
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Porta,
		Handler:           router.New(cfg.CORSOrigens, busca.NewService(cfg.Busca)),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		sc, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = srv.Shutdown(sc)
	}()

	log.Info("API de Busca no ar", "porta", cfg.Porta, "env", cfg.Env)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("servidor", "erro", err)
		os.Exit(1)
	}
}
