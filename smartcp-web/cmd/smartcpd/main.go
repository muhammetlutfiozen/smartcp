// Command smartcpd runs the Smart CP API server and, unless disabled, the
// built-in automation scheduler.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/smartcp/smartcp/internal/config"
	"github.com/smartcp/smartcp/internal/database"
	"github.com/smartcp/smartcp/internal/logger"
	_ "github.com/smartcp/smartcp/internal/modules/all"
	"github.com/smartcp/smartcp/internal/seed"
	"github.com/smartcp/smartcp/internal/server"
	"github.com/smartcp/smartcp/internal/services"
	"github.com/smartcp/smartcp/internal/tasks"
)

// version is stamped at build time with -ldflags.
var version = "1.0.0"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "smartcpd:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err == nil {
		cfg.App.Version = version
	}
	if err != nil {
		return fmt.Errorf("yapılandırma yüklenemedi: %w", err)
	}

	log := logger.New(cfg.App.LogLevel, cfg.App.Env)
	slog.SetDefault(log)
	log.Info("Smart CP başlatılıyor",
		slog.String("version", version),
		slog.String("env", cfg.App.Env),
		slog.String("addr", cfg.HTTP.Addr()))

	db, err := database.Open(cfg.Database, log)
	if err != nil {
		return err
	}
	defer db.Close()

	if err := db.Migrate(log); err != nil {
		return err
	}

	svc, err := services.New(db, cfg, log)
	if err != nil {
		return err
	}

	// Seeding is idempotent, so it runs on every boot and installs anything a
	// new release added.
	bootCtx, cancelBoot := context.WithTimeout(context.Background(), 2*time.Minute)
	if err := seed.Run(bootCtx, svc); err != nil {
		cancelBoot()
		return fmt.Errorf("başlangıç verileri kurulamadı: %w", err)
	}
	cancelBoot()

	scheduler := tasks.New(svc)
	if cfg.Cron.Enabled {
		if err := scheduler.Start(); err != nil {
			return err
		}
		defer scheduler.Stop()
	} else {
		log.Info("dahili otomasyon kapalı; harici cron kullanılacak")
	}

	srv := &http.Server{
		Addr:              cfg.HTTP.Addr(),
		Handler:           server.Router(svc, cfg, scheduler),
		ReadTimeout:       cfg.HTTP.ReadTimeout,
		ReadHeaderTimeout: 15 * time.Second,
		WriteTimeout:      cfg.HTTP.WriteTimeout,
		IdleTimeout:       cfg.HTTP.IdleTimeout,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("HTTP sunucusu dinliyor",
			slog.String("addr", cfg.HTTP.Addr()),
			slog.Int("modules", svc.Registry.Count()))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-errCh:
		return fmt.Errorf("sunucu hatası: %w", err)
	case sig := <-stop:
		log.Info("kapatma sinyali alındı", slog.String("signal", sig.String()))
	}

	// Drain in-flight requests before closing the datastore.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("düzgün kapatma başarısız: %w", err)
	}
	log.Info("Smart CP kapatıldı")
	return nil
}
