// Command server runs the Golden Hour service.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"goldenhour/internal/adapters/city"
	"goldenhour/internal/adapters/llm"
	"goldenhour/internal/adapters/postgres"
	"goldenhour/internal/config"
	"goldenhour/internal/engine"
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
	reader, err := models(cfg)
	if err != nil {
		return err
	}
	cases := engine.New(store, cityClient, reader, log)
	events := &worker.Events{Store: store, City: cityClient, Cases: cases, Log: log}
	handlers := events.Handlers()
	maps.Copy(handlers, cases.Handlers())
	pool := worker.NewPool(store, handlers, worker.Settings{Workers: 16}, log)
	saver := intake.New(store, source, pool.Wake)
	catchUp := &worker.CatchUp{Store: store, City: cityClient, Events: saver, Source: source, Log: log}

	if err := saveAdmin(ctx, store, cfg, log); err != nil {
		return err
	}
	routes := httpapi.New(cfg.CityKey, saver, store, log)
	portal := &httpapi.Portal{Store: store, Log: log, Reader: reader}
	portal.Routes(routes, cfg.WebDir)

	server := &http.Server{
		Addr:              "0.0.0.0:" + cfg.Port,
		Handler:           routes,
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

// saveAdmin creates the portal's admin from the settings.
func saveAdmin(ctx context.Context, store *postgres.Store, cfg config.Config, log *slog.Logger) error {
	if cfg.AdminEmail == "" || cfg.AdminPassword == "" {
		log.Warn("no admin account: set ADMIN_EMAIL and ADMIN_PASSWORD")
		return nil
	}
	hash, err := httpapi.HashPassword(cfg.AdminPassword)
	if err != nil {
		return err
	}
	return store.SaveAdmin(ctx, cfg.AdminEmail, hash)
}

// models returns the language models, the one to ask first at the front. See
// docs/DECISIONS.md, entry 8, for the measurements behind the order.
func models(cfg config.Config) (*llm.Reader, error) {
	var list []*llm.Model
	if cfg.MetaAPIKey != "" {
		list = append(list, llm.NewMeta(cfg.MetaAPIKey, "muse-ember-1.1", llm.Price{Input: 0.07, CacheRead: 0.002, Output: 0.35}))
	}
	if cfg.ClaudeAPIKey != "" {
		list = append(list, llm.NewClaude(cfg.ClaudeAPIKey, "claude-haiku-5-5", llm.Price{Input: 0.10, CacheRead: 0.01, Output: 0.50}))
	}
	if cfg.OpenAIAPIKey != "" { // the last resort
		list = append(list, llm.NewOpenAI(cfg.OpenAIAPIKey, "gpt-6-luna", llm.Price{Input: 0.10, CacheRead: 0.01, Output: 0.50}))
	}
	return llm.NewReader(list...)
}

// fingerprint tells keys apart without revealing them.
func fingerprint(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:4])
}
