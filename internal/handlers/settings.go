package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"kas-osis-backend/internal/models"
	"kas-osis-backend/internal/response"

	"github.com/go-chi/chi/v5"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func (h *Handler) GetSettings(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	setting, err := h.getMainSetting(ctx)
	if err != nil {
		response.HandleMongoError(w, err, "Gagal mengambil konfigurasi kas OSIS")
		return
	}

	response.Success(w, http.StatusOK, "Berhasil mengambil konfigurasi kas OSIS", setting)
}

func (h *Handler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var body struct {
		OrgName             *string                  `json:"orgName"`
		SchoolName          *string                  `json:"schoolName"`
		TreasurerName       *string                  `json:"treasurerName"`
		InitialBalance      *float64                 `json:"initialBalance"`
		KasFee              *float64                 `json:"kasFee"`
		KasFeeEffectiveDate *string                  `json:"kasFeeEffectiveDate"`
		FeeHistory          []models.FeeHistoryItem  `json:"feeHistory"`
		Holidays            []models.HolidayItem     `json:"holidays"`
		ActivePeriod        *string                  `json:"activePeriod"`
		CurrencyStyle       *string                  `json:"currencyStyle"`
		CategoriesIn        []string                 `json:"categoriesIn"`
		CategoriesOut       []string                 `json:"categoriesOut"`
	}

	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}

	updates := bson.M{"updatedAt": time.Now()}
	if body.OrgName != nil {
		updates["orgName"] = strings.TrimSpace(*body.OrgName)
	}
	if body.SchoolName != nil {
		updates["schoolName"] = strings.TrimSpace(*body.SchoolName)
	}
	if body.TreasurerName != nil {
		updates["treasurerName"] = strings.TrimSpace(*body.TreasurerName)
	}
	if body.InitialBalance != nil {
		updates["initialBalance"] = *body.InitialBalance
	}
	if body.KasFee != nil {
		updates["kasFee"] = *body.KasFee
	}
	if body.KasFeeEffectiveDate != nil {
		updates["kasFeeEffectiveDate"] = *body.KasFeeEffectiveDate
	}
	if body.FeeHistory != nil {
		updates["feeHistory"] = body.FeeHistory
	}
	if body.Holidays != nil {
		updates["holidays"] = body.Holidays
	}
	if body.ActivePeriod != nil {
		updates["activePeriod"] = *body.ActivePeriod
	}
	if body.CurrencyStyle != nil {
		updates["currencyStyle"] = *body.CurrencyStyle
	}
	if body.CategoriesIn != nil {
		updates["categoriesIn"] = body.CategoriesIn
	}
	if body.CategoriesOut != nil {
		updates["categoriesOut"] = body.CategoriesOut
	}

	// Ensure default fields exist on upsert
	_, _ = h.getMainSetting(ctx)

	opts := options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)
	var updated models.Setting
	err := h.settingsCol().FindOneAndUpdate(
		ctx,
		bson.M{"_id": "main_config"},
		bson.M{"$set": updates},
		opts,
	).Decode(&updated)
	if err != nil {
		response.HandleMongoError(w, err, "Gagal memperbarui pengaturan")
		return
	}

	response.Success(w, http.StatusOK, "Pengaturan kas berhasil diperbarui", updated)
}

func (h *Handler) AddCategory(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var body struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}

	trimmed := strings.TrimSpace(body.Name)
	if trimmed == "" {
		response.Error(w, http.StatusBadRequest, "Nama kategori wajib diisi")
		return
	}
	if body.Type != "in" && body.Type != "out" {
		response.Error(w, http.StatusBadRequest, `Tipe kategori harus "in" atau "out"`)
		return
	}

	_, _ = h.getMainSetting(ctx)

	updateField := "categoriesOut"
	label := "pengeluaran"
	if body.Type == "in" {
		updateField = "categoriesIn"
		label = "pemasukan"
	}

	opts := options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)
	var updated models.Setting
	err := h.settingsCol().FindOneAndUpdate(
		ctx,
		bson.M{"_id": "main_config"},
		bson.M{
			"$addToSet": bson.M{updateField: trimmed},
			"$set":      bson.M{"updatedAt": time.Now()},
		},
		opts,
	).Decode(&updated)
	if err != nil {
		response.HandleMongoError(w, err, "Gagal menambahkan kategori")
		return
	}

	response.Success(w, http.StatusCreated, `Kategori "`+trimmed+`" berhasil ditambahkan ke `+label, updated)
}

func (h *Handler) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	rawName := chi.URLParam(r, "name")
	name, err := url.PathUnescape(rawName)
	if err != nil {
		name = rawName
	}
	catType := r.URL.Query().Get("type")

	updateField := "categoriesOut"
	if catType == "in" {
		updateField = "categoriesIn"
	}

	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	var updated models.Setting
	err = h.settingsCol().FindOneAndUpdate(
		ctx,
		bson.M{"_id": "main_config"},
		bson.M{
			"$pull": bson.M{updateField: name},
			"$set":  bson.M{"updatedAt": time.Now()},
		},
		opts,
	).Decode(&updated)
	if err != nil {
		response.HandleMongoError(w, err, "Gagal menghapus kategori")
		return
	}

	response.Success(w, http.StatusOK, `Kategori "`+name+`" berhasil dihapus`, updated)
}
