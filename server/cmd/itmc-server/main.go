package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"itmc.se/server/internal/api"
	"itmc.se/server/internal/auth"
	"itmc.se/server/internal/config"
	"itmc.se/server/internal/db"
	"itmc.se/server/internal/version"
	"itmc.se/server/internal/ws"
)

func main() {
	configPath := flag.String("config", "server.toml", "Path to TOML configuration file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	store, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("database error: %v", err)
	}
	defer store.Close()

	mode, _ := store.JournalMode()
	log.Printf("SQLite opened at %s (journal_mode=%s)", cfg.DBPath, mode)

	wa, err := auth.NewWebAuthnManager(cfg, store)
	if err != nil {
		log.Fatalf("webauthn error: %v", err)
	}

	hub := ws.NewHub(store)
	srv, err := api.NewServer(cfg, store, wa, hub)
	if err != nil {
		log.Fatalf("api init error: %v", err)
	}

	// Periodic cleanup of expired sessions
	stopCleanup := make(chan struct{})
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				_ = store.CleanupExpiredSessions()
			case <-stopCleanup:
				return
			}
		}
	}()

	httpServer := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("ITMC server v%s listening on %s (public_url=%s, rp_id=%s)", version.Version, cfg.ListenAddr, cfg.PublicURL, cfg.RPID)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server error: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	log.Println("Shutting down ITMC server...")
	close(stopCleanup)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}
