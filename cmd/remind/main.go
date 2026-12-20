package main

import (
	"context"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"prayer-reminder/internal/config"
	httpx "prayer-reminder/internal/http"
	"prayer-reminder/internal/service"
	"prayer-reminder/internal/store"
)

func main() {
	// Muat .env di direktori kerja (opsional); env asli tetap menang.
	if path := ".env"; config.LoadDotEnv(path) != nil {
		log.Printf("catatan: gagal memuat %s", path)
	}
	cfg := config.Load()

	db, err := store.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("gagal membuka database: %v", err)
	}
	defer db.Close()

	repo := store.NewRepo(db)

	var fetcher service.PrayerFetcher
	switch cfg.PrayerProvider {
	case "aladhan":
		fetcher = service.NewChainFetcher(service.NewAladhanFetcher(), service.NewMyQuranFetcher())
	default:
		fetcher = service.NewChainFetcher(service.NewMyQuranFetcher(), service.NewAladhanFetcher())
	}

	var ai service.AIComposer
	if cfg.AIEnabled {
		ai = service.NewOpenAIClient(cfg.AIBaseURL, cfg.AIAPIKey, cfg.AIModel)
	}

	mailer := &service.SMTPMailer{
		Host: cfg.SMTPHost,
		Port: cfg.SMTPPort,
		User: cfg.SMTPUser,
		Pass: cfg.SMTPPass,
		From: cfg.SMTPFrom,
	}

	svc := service.NewReminderService(repo, fetcher, ai, mailer, cfg.Timezone)
	srv := httpx.NewServer(svc, cfg, cfg.Timezone)

	// Scheduler ticker 60 detik.
	go func() {
		ticker := time.NewTicker(cfg.TickInterval)
		defer ticker.Stop()
		for range ticker.C {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			svc.RunDue(ctx)
			cancel()
		}
	}()

	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("prayer-remind listening on http://%s (db=%s, tz=%s, city=%s, time=%s, ai=%v)",
		cfg.Addr, cfg.DBPath, cfg.TimezoneStr, cfg.DefaultCityName, cfg.DefaultTime, cfg.AIEnabled)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdown)
	}()

	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}
