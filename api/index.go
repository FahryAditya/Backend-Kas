package handler

import (
	"net/http"
	"sync"

	"kas-osis-backend/pkg/config"
	"kas-osis-backend/pkg/database"
	"kas-osis-backend/pkg/handlers"
	"kas-osis-backend/pkg/response"
	"kas-osis-backend/pkg/router"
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
