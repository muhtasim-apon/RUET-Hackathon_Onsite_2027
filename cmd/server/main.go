// Command server runs the Golden Hour service.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"goldenhour/internal/adapters/city"
	"goldenhour/internal/adapters/postgres"
	"goldenhour/internal/config"
	"goldenhour/internal/httpapi"
	"goldenhour/internal/intake"
	"goldenhour/internal/logging"
	"goldenhour/internal/worker"
)

const (
	catchUpEvery    = 30 * time.Second
	shutdownTimeout = 8 * time.Second
)

func main() {
	log := logging.New(os.Stdout)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, log); err != nil {
		log.Error("stopped", "err", err)
		os.Exit(1)
	}
}

// run connects the parts of the service and works until ctx ends.
func run(ctx context.Context, log *slog.Logger) error {
	cfg, err := config.Load(".env")
	if err != nil {
		return err
	}
	store, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer store.Close()

	source := postgres.Source{Env: cfg.CityEnv, KeyFingerprint: fingerprint(cfg.CityKey)}
	cityClient := city.NewClient(cfg.CityURL, cfg.CityKey)
	events := &worker.Events{Store: store, City: cityClient, Log: log}
	pool := worker.NewPool(store, events.Handlers(), worker.Settings{}, log)
	saver := intake.New(store, source, pool.Wake)
	catchUp := &worker.CatchUp{Store: store, City: cityClient, Events: saver, Source: source, Log: log}

	server := &http.Server{
		Addr:              "0.0.0.0:" + cfg.Port,
		Handler:           httpapi.New(cfg.CityKey, saver, store, log),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       time.Minute,
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var background sync.WaitGroup
	background.Go(func() { pool.Run(ctx) })
	background.Go(func() { catchUp.Run(ctx, catchUpEvery) })

	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	log.Info("ready", "port", cfg.Port, "city", cfg.CityEnv)

	select {
	case <-ctx.Done():
		log.Info("stopping")
		err = nil
	case err = <-failed:
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
	}
	cancel()
	deadline, done := context.WithTimeout(context.Background(), shutdownTimeout)
	defer done()
	shutdownErr := server.Shutdown(deadline)
	background.Wait()
	return errors.Join(err, shutdownErr)
}

// fingerprint tells keys apart without revealing them.
func fingerprint(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:4])
}
