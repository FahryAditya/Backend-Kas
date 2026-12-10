package main

import (
	"context"
	"log"
	"time"

	"kas-osis-backend/internal/config"
	"kas-osis-backend/internal/database"
	"kas-osis-backend/internal/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func main() {
	cfg := config.Load()
	log.Println("[Seeder] Menghubungkan ke database:", cfg.MongoURI)

	db, err := database.Connect(cfg.MongoURI)
	if err != nil {
		log.Fatalf("[Seeder Gagal] %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = db.Client.Disconnect(ctx)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	def := models.DefaultSetting()
	opts := options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)
	var setting models.Setting
	err = db.Database.Collection("settings").FindOneAndUpdate(
		ctx,
		bson.M{"_id": "main_config"},
		bson.M{
			"$set": bson.M{
				"orgName":             def.OrgName,
				"schoolName":          def.SchoolName,
				"treasurerName":       def.TreasurerName,
				"initialBalance":      def.InitialBalance,
				"kasFee":              def.KasFee,
				"kasFeeEffectiveDate": def.KasFeeEffectiveDate,
				"activePeriod":        def.ActivePeriod,
				"currencyStyle":       def.CurrencyStyle,
				"categoriesIn":        def.CategoriesIn,
				"categoriesOut":       def.CategoriesOut,
				"updatedAt":           time.Now(),
			},
			"$setOnInsert": bson.M{
				"createdAt":  time.Now(),
				"feeHistory": []models.FeeHistoryItem{},
				"holidays":   []models.HolidayItem{},
			},
		},
		opts,
	).Decode(&setting)
	if err != nil {
		log.Fatalf("[Seeder Gagal] %v", err)
	}

	log.Println("--------------------------------------------------")
	log.Println("[Seeder SUKSES] Konfigurasi Kas OSIS berhasil disiapkan!")
	log.Printf("Organisasi  : %s", setting.OrgName)
	log.Printf("Sekolah     : %s", setting.SchoolName)
	log.Printf("Bendahara   : %s", setting.TreasurerName)
	log.Printf("Kas/Minggu  : Rp %.0f", setting.KasFee)
	log.Println("--------------------------------------------------")
}
