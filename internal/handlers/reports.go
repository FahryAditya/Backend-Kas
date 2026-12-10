package handlers

import (
	"context"
	"math"
	"net/http"
	"time"

	"kas-osis-backend/internal/response"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

func (h *Handler) GetReportSummary(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	period := r.URL.Query().Get("period")

	setting, err := h.getMainSetting(ctx)
	initialBalance := float64(4752300)
	activePeriod := "2026-10"
	if err == nil && setting != nil {
		initialBalance = setting.InitialBalance
		if period != "" {
			activePeriod = period
		} else if setting.ActivePeriod != "" {
			activePeriod = setting.ActivePeriod
		}
	} else if period != "" {
		activePeriod = period
	}

	// 1. Agregasi Total Arus Kas Keseluruhan
	totalPipeline := mongo.Pipeline{
		{{Key: "$group", Value: bson.M{
			"_id":   "$type",
			"total": bson.M{"$sum": "$amount"},
			"count": bson.M{"$sum": 1},
		}}},
	}
	totalCur, err := h.transactionsCol().Aggregate(ctx, totalPipeline)
	if err != nil {
		response.HandleMongoError(w, err, "Gagal menghitung ringkasan laporan")
		return
	}
	defer totalCur.Close(ctx)

	var totalIncome, totalExpense float64
	var totalAgg []struct {
		ID    string  `bson:"_id"`
		Total float64 `bson:"total"`
	}
	if err := totalCur.All(ctx, &totalAgg); err == nil {
		for _, item := range totalAgg {
			if item.ID == "in" {
				totalIncome = item.Total
			} else if item.ID == "out" {
				totalExpense = item.Total
			}
		}
	}

	finalBalance := initialBalance + totalIncome - totalExpense

	// 2. Agregasi Arus Kas Bulan yang Dipilih
	monthPipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"date": primitive.Regex{Pattern: "^" + activePeriod}}}},
		{{Key: "$group", Value: bson.M{
			"_id":   "$type",
			"total": bson.M{"$sum": "$amount"},
		}}},
	}
	monthCur, err := h.transactionsCol().Aggregate(ctx, monthPipeline)
	var monthIncome, monthExpense float64
	if err == nil {
		defer monthCur.Close(ctx)
		var monthAgg []struct {
			ID    string  `bson:"_id"`
			Total float64 `bson:"total"`
		}
		if err := monthCur.All(ctx, &monthAgg); err == nil {
			for _, item := range monthAgg {
				if item.ID == "in" {
					monthIncome = item.Total
				} else if item.ID == "out" {
					monthExpense = item.Total
				}
			}
		}
	}

	// 3. Agregasi Kategori untuk Donut Chart
	catPipeline := mongo.Pipeline{
		{{Key: "$group", Value: bson.M{
			"_id":   bson.M{"type": "$type", "category": "$category"},
			"total": bson.M{"$sum": "$amount"},
			"count": bson.M{"$sum": 1},
		}}},
		{{Key: "$project", Value: bson.M{
			"_id":      0,
			"type":     "$_id.type",
			"category": "$_id.category",
			"total":    "$total",
			"count":    "$count",
		}}},
		{{Key: "$sort", Value: bson.M{"total": -1}}},
	}
	catCur, err := h.transactionsCol().Aggregate(ctx, catPipeline)
	type categoryBreakdownItem struct {
		Type     string  `bson:"type" json:"type"`
		Category string  `bson:"category" json:"category"`
		Total    float64 `bson:"total" json:"total"`
		Count    int     `bson:"count" json:"count"`
	}
	categoryBreakdown := []categoryBreakdownItem{}
	if err == nil {
		defer catCur.Close(ctx)
		_ = catCur.All(ctx, &categoryBreakdown)
	}

	// 4. Agregasi Saldo Kas Tunai vs Kas Digital
	walletPipeline := mongo.Pipeline{
		{{Key: "$group", Value: bson.M{
			"_id": bson.M{
				"walletType": bson.M{"$ifNull": bson.A{"$walletType", "cash"}},
				"type":       "$type",
			},
			"total": bson.M{"$sum": "$amount"},
		}}},
	}
	walletCur, err := h.transactionsCol().Aggregate(ctx, walletPipeline)
	var cashIn, cashOut, digitalIn, digitalOut float64
	if err == nil {
		defer walletCur.Close(ctx)
		var walletAgg []struct {
			ID struct {
				WalletType string `bson:"walletType"`
				Type       string `bson:"type"`
			} `bson:"_id"`
			Total float64 `bson:"total"`
		}
		if err := walletCur.All(ctx, &walletAgg); err == nil {
			for _, wItem := range walletAgg {
				if wItem.ID.WalletType == "digital" {
					if wItem.ID.Type == "in" {
						digitalIn = wItem.Total
					} else if wItem.ID.Type == "out" {
						digitalOut = wItem.Total
					}
				} else {
					if wItem.ID.Type == "in" {
						cashIn = wItem.Total
					} else if wItem.ID.Type == "out" {
						cashOut = wItem.Total
					}
				}
			}
		}
	}

	cashBalance := initialBalance + cashIn - cashOut
	digitalBalance := digitalIn - digitalOut

	surplus := totalIncome - totalExpense
	if surplus < 0 {
		surplus = 0
	}

	var incomePct, expensePct int
	if totalIncome+totalExpense > 0 {
		incomePct = int(math.Round((totalIncome / (totalIncome + totalExpense)) * 100))
		expensePct = int(math.Round((totalExpense / (totalIncome + totalExpense)) * 100))
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"message": "Berhasil mengambil ringkasan laporan kas OSIS",
		"period":  activePeriod,
		"data": map[string]interface{}{
			"initialBalance": initialBalance,
			"totalIncome":    totalIncome,
			"totalExpense":   totalExpense,
			"finalBalance":   finalBalance,
			"cashBalance":    cashBalance,
			"digitalBalance": digitalBalance,
			"monthIncome":    monthIncome,
			"monthExpense":   monthExpense,
			"surplus":        surplus,
			"ratios": map[string]int{
				"incomePercentage":  incomePct,
				"expensePercentage": expensePct,
			},
			"categoryBreakdown": categoryBreakdown,
		},
	})
}
