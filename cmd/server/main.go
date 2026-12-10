package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"kas-osis-backend/pkg/config"
	"kas-osis-backend/pkg/database"
	"kas-osis-backend/pkg/handlers"
	"kas-osis-backend/pkg/response"
	"kas-osis-backend/pkg/router"
)

func main() {
	cfg := config.Load()

	var (
		mu      sync.Mutex
		app     http.Handler
		dbConn  *database.DB
	)

	getRouter := func() (http.Handler, error) {
		mu.Lock()
		defer mu.Unlock()
		if app != nil {
			return app, nil
		}
		db, err := database.Connect(cfg.MongoURI)
		if err != nil {
			return nil, err
		}
		dbConn = db
		h := handlers.NewHandler(db.Database, cfg)
		app = router.New(h, cfg)
		return app, nil
	}

	// Pre-connect in background or at startup without crashing the server if DB is temporarily unreachable
	if _, err := getRouter(); err != nil {
		log.Printf("[MongoDB Warning] Koneksi awal gagal (akan dicoba ulang saat request): %v", err)
	}

	defer func() {
		if dbConn != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = dbConn.Client.Disconnect(ctx)
		}
	}()

	rootHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/api/health" {
			w.Header().Set("Access-Control-Allow-Origin", cfg.CORSOrigin)
			if r.URL.Path == "/" {
				response.JSON(w, http.StatusOK, map[string]interface{}{
					"app":           "Kas OSIS REST API",
					"status":        "Active",
					"platform":      "Go Chi HTTP Server",
					"version":       "2.0.0",
					"documentation": "/api/health",
				})
				return
			}
			response.JSON(w, http.StatusOK, map[string]interface{}{
				"success":   true,
				"message":   "Backend Kas OSIS API (Go) berjalan dengan baik",
				"timestamp": time.Now().UTC().Format(time.RFC3339),
			})
			return
		}

		rt, err := getRouter()
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "Gagal terhubung ke database: "+err.Error())
			return
		}
		rt.ServeHTTP(w, r)
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           rootHandler,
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
