package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"kas-osis-backend/internal/config"
	"kas-osis-backend/internal/database"
	"kas-osis-backend/internal/handlers"
	"kas-osis-backend/internal/router"
)

func main() {
	cfg := config.Load()

	db, err := database.Connect(cfg.MongoURI)
	if err != nil {
		log.Fatalf("[MongoDB Error] Gagal terhubung ke database: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = db.Client.Disconnect(ctx)
	}()

	h := handlers.NewHandler(db.Database, cfg)
	r := router.New(h, cfg)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Println("====================================================")
		log.Printf("🚀 Server Kas OSIS (Go) berjalan pada port: %s", cfg.Port)
		log.Printf("📡 URL API: http://localhost:%s/api", cfg.Port)
		log.Printf("🩺 Health check: http://localhost:%s/api/health", cfg.Port)
		log.Println("====================================================")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[Server Error] %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGTERM, syscall.SIGINT)
	sig := <-quit
	log.Printf("\n[Server] Menerima sinyal %s. Menutup server dengan aman...", sig)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("[Server] Forced shutdown: %v", err)
	}
	log.Println("[Server] Koneksi HTTP ditutup.")
}
