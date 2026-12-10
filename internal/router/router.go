package router

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"kas-osis-backend/internal/config"
	"kas-osis-backend/internal/handlers"
	"kas-osis-backend/internal/response"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

func New(h *handlers.Handler, cfg *config.Config) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.StripSlashes)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	if cfg.AppEnv != "production" && cfg.AppEnv != "test" {
		r.Use(middleware.Logger)
	}

	allowedOrigins := []string{"*"}
	if cfg.CORSOrigin != "" && cfg.CORSOrigin != "*" {
		parts := strings.Split(cfg.CORSOrigin, ",")
		allowedOrigins = make([]string, 0, len(parts))
		for _, p := range parts {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				allowedOrigins = append(allowedOrigins, trimmed)
			}
		}
	}

	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: allowedOrigins,
		AllowedMethods: []string{"GET", "POST", "PUT", "DELETE", "PATCH", "OPTIONS"},
		AllowedHeaders: []string{"Content-Type", "Authorization"},
		MaxAge:         300,
	}))

	// Root Status
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		response.JSON(w, http.StatusOK, map[string]interface{}{
			"app":           "Kas OSIS REST API",
			"status":        "Active",
			"platform":      "Go Chi HTTP Server",
			"version":       "2.0.0",
			"documentation": "/api/health",
		})
	})

	// API Routes
	r.Route("/api", func(api chi.Router) {
		api.Get("/health", func(w http.ResponseWriter, r *http.Request) {
			response.JSON(w, http.StatusOK, map[string]interface{}{
				"success":   true,
				"message":   "Backend Kas OSIS API (Go) berjalan dengan baik",
				"timestamp": time.Now().UTC().Format(time.RFC3339),
			})
		})

		api.Route("/settings", func(sr chi.Router) {
			sr.Get("/", h.GetSettings)
			sr.Put("/", h.UpdateSettings)
			sr.Post("/categories", h.AddCategory)
			sr.Delete("/categories/{name}", h.DeleteCategory)
		})

		api.Route("/members", func(mr chi.Router) {
			mr.Get("/", h.GetMembers)
			mr.Get("/{id}", h.GetMemberByID)
			mr.Post("/", h.CreateMember)
			mr.Post("/bulk", h.BulkCreateMembers)
			mr.Put("/{id}", h.UpdateMember)
			mr.Delete("/{id}", h.DeleteMember)
		})

		api.Route("/transactions", func(tr chi.Router) {
			tr.Get("/", h.GetTransactions)
			tr.Post("/", h.CreateTransaction)
			tr.Put("/{id}", h.UpdateTransaction)
			tr.Delete("/", h.DeleteAllTransactions)
			tr.Delete("/{id}", h.DeleteTransaction)
			tr.Post("/kas-payment", h.CreateKasPayment)
			tr.Post("/kas-payment/bulk", h.CreateBulkKasPayment)
		})

		api.Route("/reports", func(rr chi.Router) {
			rr.Get("/summary", h.GetReportSummary)
		})

		api.Route("/payment", func(pr chi.Router) {
			pr.Post("/create-order", h.CreateOrder)
			pr.Get("/status/{orderId}", h.GetOrderStatus)
			pr.Post("/webhook", h.HandleWebhook)
			pr.Get("/webhook", func(w http.ResponseWriter, r *http.Request) {
				response.JSON(w, http.StatusOK, map[string]interface{}{
					"success": true,
					"message": "Midtrans Webhook Endpoint Active",
				})
			})
			pr.Post("/simulate/{orderId}", h.SimulatePayment)
		})

		api.Route("/agendas", func(ar chi.Router) {
			ar.Get("/", h.GetAllAgendas)
			ar.Get("/{id}", h.GetAgendaByID)
			ar.Post("/", h.CreateAgenda)
			ar.Delete("/{id}", h.DeleteAgenda)
			ar.Post("/{id}/pay", h.PayParticipant)
			ar.Post("/{id}/cancel", h.CancelPayment)
			ar.Post("/{id}/bulk-pay", h.BulkPayClass)
		})
	})

	// Fallback 404
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		response.Error(w, http.StatusNotFound, fmt.Sprintf("Endpoint tidak ditemukan: %s %s", r.Method, r.URL.RequestURI()))
	})

	return r
}
