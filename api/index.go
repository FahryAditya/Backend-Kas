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
	once    sync.Once
	app     http.Handler
	initErr error
)

func Handler(w http.ResponseWriter, r *http.Request) {
	once.Do(func() {
		cfg := config.Load()
		db, err := database.Connect(cfg.MongoURI)
		if err != nil {
			initErr = err
			return
		}
		h := handlers.NewHandler(db.Database, cfg)
		app = router.New(h, cfg)
	})

	if initErr != nil {
		response.Error(w, http.StatusInternalServerError, "Gagal terhubung ke database: "+initErr.Error())
		return
	}

	app.ServeHTTP(w, r)
}
