// Command api menjalankan Medikita API: REST API rumah sakit (booking, antrian, rekam medis).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"go.uber.org/zap"

	"github.com/aulansah/medikita-api/internal/config"
	"github.com/aulansah/medikita-api/internal/database"
	"github.com/aulansah/medikita-api/internal/logger"
	"github.com/aulansah/medikita-api/internal/server"
	"github.com/aulansah/medikita-api/migrations"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "medikita-api gagal start:", err)
		os.Exit(1)
	}
}

func run() error {
	envFile := flag.String("env", ".env", "lokasi file env (opsional)")
	migrateOnly := flag.Bool("migrate-only", false, "jalankan migrasi lalu keluar")
	flag.Parse()

	cfg, err := config.Load(*envFile)
	if err != nil {
		return err
	}
	log, err := logger.New(cfg.App.Env, cfg.App.LogLevel)
	if err != nil {
		return err
	}
	defer func() { _ = log.Sync() }()

	db, err := database.NewPostgres(cfg.Database, cfg.App.Env, log)
	if err != nil {
		return err
	}
	defer func() { _ = database.ClosePostgres(db) }()

	if cfg.Database.AutoMigrate || *migrateOnly {
		if err := database.NewMigrator(db, migrations.Files, migrations.Dir, log).Up(); err != nil {
			return err
		}
		log.Info("migrasi database selesai")
	}
	if *migrateOnly {
		return nil
	}

	cache, err := database.NewRedis(cfg.Redis, log)
	if err != nil {
		return fmt.Errorf("redis: %w", err)
	}
	defer func() { _ = cache.Close() }()

	srv := server.New(cfg, db, cache, log)

	// Graceful shutdown: tangkap SIGINT/SIGTERM, beri waktu request berjalan selesai.
	errCh := make(chan error, 1)
	go func() {
		if err := srv.Listen(); err != nil {
			errCh <- err
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	select {
	case err := <-errCh:
		return err
	case sig := <-stop:
		log.Info("sinyal berhenti diterima", zap.String("signal", sig.String()))
	}

	ctx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	log.Info("medikita-api berhenti dengan rapi")
	return nil
}
