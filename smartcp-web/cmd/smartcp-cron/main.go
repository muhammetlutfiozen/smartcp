// Command smartcp-cron runs the automation tasks once and exits. It is the
// entry point for an external scheduler (system cron, Kubernetes CronJob).
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/smartcp/smartcp/internal/config"
	"github.com/smartcp/smartcp/internal/database"
	"github.com/smartcp/smartcp/internal/logger"
	_ "github.com/smartcp/smartcp/internal/modules/all"
	"github.com/smartcp/smartcp/internal/services"
	"github.com/smartcp/smartcp/internal/tasks"
)

func main() {
	taskName := flag.String("task", "", "sadece bu görevi çalıştır (boşsa hepsi)")
	list := flag.Bool("list", false, "kayıtlı görevleri listele")
	timeout := flag.Duration("timeout", 30*time.Minute, "toplam çalışma zaman aşımı")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		fail("yapılandırma yüklenemedi: %v", err)
	}
	log := logger.New(cfg.App.LogLevel, cfg.App.Env)
	slog.SetDefault(log)

	db, err := database.Open(cfg.Database, log)
	if err != nil {
		fail("veritabanı açılamadı: %v", err)
	}
	defer db.Close()

	svc, err := services.New(db, cfg, log)
	if err != nil {
		fail("servisler başlatılamadı: %v", err)
	}
	scheduler := tasks.New(svc)

	if *list {
		for _, task := range scheduler.Tasks() {
			fmt.Printf("%-26s %-34s %s\n", task.Name, task.Schedule, task.Title)
		}
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	if *taskName != "" {
		result, err := scheduler.RunTask(ctx, *taskName)
		if err != nil {
			fail("görev başarısız: %v", err)
		}
		printJSON(result)
		return
	}
	printJSON(scheduler.RunAll(ctx))
}

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "smartcp-cron: "+format+"\n", args...)
	os.Exit(1)
}
