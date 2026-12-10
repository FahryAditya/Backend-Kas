package handlers

import (
	"context"
	"strings"
	"time"

	"kas-osis-backend/internal/config"
	"kas-osis-backend/internal/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

type Handler struct {
	DB  *mongo.Database
	Cfg *config.Config
}

func NewHandler(db *mongo.Database, cfg *config.Config) *Handler {
	return &Handler{
		DB:  db,
		Cfg: cfg,
	}
}

func (h *Handler) settingsCol() *mongo.Collection {
	return h.DB.Collection("settings")
}

func (h *Handler) membersCol() *mongo.Collection {
	return h.DB.Collection("members")
}

func (h *Handler) transactionsCol() *mongo.Collection {
	return h.DB.Collection("transactions")
}

func (h *Handler) paymentOrdersCol() *mongo.Collection {
	return h.DB.Collection("paymentorders")
}

func (h *Handler) agendasCol() *mongo.Collection {
	return h.DB.Collection("agendas")
}

func (h *Handler) getMainSetting(ctx context.Context) (*models.Setting, error) {
	var setting models.Setting
	err := h.settingsCol().FindOne(ctx, bson.M{"_id": "main_config"}).Decode(&setting)
	if err == mongo.ErrNoDocuments {
		def := models.DefaultSetting()
		_, insErr := h.settingsCol().InsertOne(ctx, def)
		if insErr != nil {
			return nil, insErr
		}
		return &def, nil
	}
	if err != nil {
		return nil, err
	}
	return &setting, nil
}

func toTitleCase(str string) string {
	fields := strings.Fields(strings.TrimSpace(str))
	for i, w := range fields {
		lower := strings.ToLower(w)
		if len(lower) > 0 {
			fields[i] = strings.ToUpper(lower[:1]) + lower[1:]
		}
	}
	return strings.Join(fields, " ")
}

func collapseSpaces(str string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(str)), " ")
}

func getTodayDate() string {
	return time.Now().Format("2006-01-02")
}

func getCurrentTime() string {
	return time.Now().Format("03:04 PM")
}
