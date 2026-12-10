package handler

import (
	"net/http"
	"sync"

	"kas-osis-backend/internal/config"
	"kas-osis-backend/internal/database"
	"kas-osis-backend/internal/handlers"
	"kas-osis-backend/internal/response"
	"kas-osis-backend/internal/router"
)

var (
	mu  sync.Mutex
	app http.Handler
)

func getApp() (http.Handler, error) {
	mu.Lock()
	defer mu.Unlock()

	if app != nil {
		return app, nil
	}

	cfg := config.Load()
	db, err := database.Connect(cfg.MongoURI)
	if err != nil {
		return nil, err
	}

	h := handlers.NewHandler(db.Database, cfg)
	app = router.New(h, cfg)
	return app, nil
}

func Handler(w http.ResponseWriter, r *http.Request) {
	routerApp, err := getApp()
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "Gagal terhubung ke database: "+err.Error())
		return
	}

	routerApp.ServeHTTP(w, r)
}
