package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"kas-osis-backend/internal/models"
	"kas-osis-backend/internal/response"

	"github.com/go-chi/chi/v5"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func getGradeLevel(className string) int {
	if className == "" {
		return 10
	}
	norm := strings.ToUpper(strings.TrimSpace(className))
	if strings.Contains(norm, "XI") || strings.Contains(norm, "11") || strings.HasPrefix(norm, "KELAS 11") {
		return 11
	}
	return 10
}

func (h *Handler) GetAllAgendas(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	cur, err := h.agendasCol().Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}))
	if err != nil {
		response.HandleMongoError(w, err, "Gagal mengambil daftar agenda")
		return
	}
	defer cur.Close(ctx)

	agendas := []models.Agenda{}
	if err := cur.All(ctx, &agendas); err != nil {
		response.HandleMongoError(w, err, "Gagal membaca daftar agenda")
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"message": "Berhasil mengambil daftar agenda",
		"total":   len(agendas),
		"data":    agendas,
	})
}

func (h *Handler) GetAgendaByID(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	oid, err := primitive.ObjectIDFromHex(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "Format ID agenda tidak valid")
		return
	}

	var agenda models.Agenda
	err = h.agendasCol().FindOne(ctx, bson.M{"_id": oid}).Decode(&agenda)
	if err == mongo.ErrNoDocuments {
		response.Error(w, http.StatusNotFound, "Agenda tidak ditemukan")
		return
	}
	if err != nil {
		response.HandleMongoError(w, err, "Gagal mengambil detail agenda")
		return
	}

	response.Success(w, http.StatusOK, "Berhasil mengambil detail agenda", agenda)
}

func (h *Handler) CreateAgenda(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	var body struct {
		Title            string  `json:"title"`
		Description      string  `json:"description"`
		FeeAmount        float64 `json:"feeAmount"`
		TargetAudience   string  `json:"targetAudience"`
		MergeWithMainKas bool    `json:"mergeWithMainKas"`
		DueDate          *string `json:"dueDate"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}

	if strings.TrimSpace(body.Title) == "" {
		response.Error(w, http.StatusBadRequest, "Nama agenda/kegiatan wajib diisi")
		return
	}
	if body.FeeAmount <= 0 {
		response.Error(w, http.StatusBadRequest, "Nominal iuran harus lebih besar dari 0")
		return
	}

	target := body.TargetAudience
	if target == "" {
		target = "allClasses"
	}

	cur, err := h.membersCol().Find(ctx, bson.M{"isActive": true}, options.Find().SetSort(bson.D{{Key: "name", Value: 1}}))
	if err != nil {
		response.HandleMongoError(w, err, "Gagal mengambil data anggota")
		return
	}
	defer cur.Close(ctx)

	var members []models.Member
	if err := cur.All(ctx, &members); err != nil {
		response.HandleMongoError(w, err, "Gagal membaca data anggota")
		return
	}

	participants := make([]models.AgendaParticipant, 0, len(members))
	for _, m := range members {
		grade := getGradeLevel(m.ClassName)
		include := target == "allClasses" || (target == "class10" && grade == 10) || (target == "class11" && grade == 11)
		if include {
			participants = append(participants, models.AgendaParticipant{
				MemberID:   m.ID.Hex(),
				MemberName: m.Name,
				ClassName:  m.ClassName,
				Grade:      grade,
				IsPaid:     false,
				PaidAmount: 0,
				WalletType: "cash",
				Recorder:   "Bendahara",
			})
		}
	}

	now := time.Now()
	agenda := models.Agenda{
		ID:               primitive.NewObjectID(),
		Title:            strings.TrimSpace(body.Title),
		Description:      strings.TrimSpace(body.Description),
		FeeAmount:        body.FeeAmount,
		TargetAudience:   target,
		MergeWithMainKas: body.MergeWithMainKas,
		CreatedAtDate:    getTodayDate(),
		DueDate:          body.DueDate,
		Participants:     participants,
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	if _, err := h.agendasCol().InsertOne(ctx, agenda); err != nil {
		response.HandleMongoError(w, err, "Gagal membuat agenda")
		return
	}

	response.Success(w, http.StatusCreated, "Agenda dan alokasi peserta berhasil dibuat", agenda)
}

func (h *Handler) PayParticipant(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	oid, err := primitive.ObjectIDFromHex(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "Format ID agenda tidak valid")
		return
	}

	var body struct {
		MemberID   string  `json:"memberId"`
		Amount     float64 `json:"amount"`
		Recorder   string  `json:"recorder"`
		Note       string  `json:"note"`
		WalletType string  `json:"walletType"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}

	var agenda models.Agenda
	err = h.agendasCol().FindOne(ctx, bson.M{"_id": oid}).Decode(&agenda)
	if err == mongo.ErrNoDocuments {
		response.Error(w, http.StatusNotFound, "Agenda tidak ditemukan")
		return
	}
	if err != nil {
		response.HandleMongoError(w, err, "Gagal mengambil agenda")
		return
	}

	idx := -1
	for i, p := range agenda.Participants {
		if p.MemberID == body.MemberID {
			idx = i
			break
		}
	}
	if idx == -1 {
		response.Error(w, http.StatusNotFound, "Peserta tidak ditemukan dalam agenda ini")
		return
	}

	p := &agenda.Participants[idx]
	if p.PaidAmount >= agenda.FeeAmount {
		response.Error(w, http.StatusBadRequest, "Peserta ini sudah berstatus lunas")
		return
	}

	payAmount := body.Amount
	if payAmount <= 0 {
		payAmount = agenda.FeeAmount - p.PaidAmount
	}
	newTotalPaid := p.PaidAmount + payAmount
	isFullLunas := newTotalPaid >= agenda.FeeAmount

	recorder := strings.TrimSpace(body.Recorder)
	if recorder == "" {
		recorder = "Bendahara OSIS"
	}
	walletType := "cash"
	if body.WalletType == "digital" {
		walletType = "digital"
	}

	today := getTodayDate()
	nowTime := getCurrentTime()
	var txID *string

	if agenda.MergeWithMainKas {
		suffix := " (Cicilan)"
		if isFullLunas {
			suffix = " (Pelunasan)"
		}
		note := body.Note
		if note == "" {
			statusTxt := fmt.Sprintf("Cicilan Rp%.0f", payAmount)
			if payAmount >= agenda.FeeAmount {
				statusTxt = "Lunas"
			}
			note = fmt.Sprintf("Pembayaran iuran %s (%s)", agenda.Title, statusTxt)
		}

		now := time.Now()
		tx := models.Transaction{
			ID:             primitive.NewObjectID(),
			Type:           "in",
			Title:          fmt.Sprintf("Iuran %s - %s%s", agenda.Title, p.MemberName, suffix),
			Category:       "Iuran Agenda",
			Amount:         payAmount,
			Date:           today,
			Time:           nowTime,
			Recorder:       recorder,
			IconBrand:      "general",
			AllocatedWeeks: []string{},
			WeeksCount:     1,
			WalletType:     walletType,
			Note:           note,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		if _, err := h.transactionsCol().InsertOne(ctx, tx); err == nil {
			s := tx.ID.Hex()
			txID = &s
		}
	}

	paidAt := today + " " + nowTime
	p.IsPaid = isFullLunas
	p.PaidAmount = newTotalPaid
	p.PaidAt = &paidAt
	p.TransactionID = txID
	p.WalletType = walletType
	p.Recorder = recorder
	p.Note = body.Note
	agenda.UpdatedAt = time.Now()

	_, err = h.agendasCol().UpdateOne(ctx, bson.M{"_id": oid}, bson.M{
		"$set": bson.M{
			"participants": agenda.Participants,
			"updatedAt":    agenda.UpdatedAt,
		},
	})
	if err != nil {
		response.HandleMongoError(w, err, "Gagal menyimpan pembayaran peserta")
		return
	}

	response.Success(w, http.StatusOK, fmt.Sprintf("Pembayaran %s berhasil dicatat", p.MemberName), agenda)
}

func (h *Handler) CancelPayment(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	oid, err := primitive.ObjectIDFromHex(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "Format ID agenda tidak valid")
		return
	}

	var body struct {
		MemberID string `json:"memberId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}

	var agenda models.Agenda
	err = h.agendasCol().FindOne(ctx, bson.M{"_id": oid}).Decode(&agenda)
	if err == mongo.ErrNoDocuments {
		response.Error(w, http.StatusNotFound, "Agenda tidak ditemukan")
		return
	}
	if err != nil {
		response.HandleMongoError(w, err, "Gagal mengambil agenda")
		return
	}

	idx := -1
	for i, p := range agenda.Participants {
		if p.MemberID == body.MemberID {
			idx = i
			break
		}
	}
	if idx == -1 {
		response.Error(w, http.StatusNotFound, "Peserta tidak ditemukan dalam agenda ini")
		return
	}

	p := &agenda.Participants[idx]
	if !p.IsPaid {
		response.Error(w, http.StatusBadRequest, "Peserta belum bayar, tidak ada pembayaran yang dibatalkan")
		return
	}

	if p.TransactionID != nil && *p.TransactionID != "" {
		if txOID, err := primitive.ObjectIDFromHex(*p.TransactionID); err == nil {
			_, _ = h.transactionsCol().DeleteOne(ctx, bson.M{"_id": txOID})
		}
	}

	p.IsPaid = false
	p.PaidAmount = 0
	p.PaidAt = nil
	p.TransactionID = nil
	agenda.UpdatedAt = time.Now()

	_, err = h.agendasCol().UpdateOne(ctx, bson.M{"_id": oid}, bson.M{
		"$set": bson.M{
			"participants": agenda.Participants,
			"updatedAt":    agenda.UpdatedAt,
		},
	})
	if err != nil {
		response.HandleMongoError(w, err, "Gagal membatalkan pembayaran")
		return
	}

	response.Success(w, http.StatusOK, fmt.Sprintf("Pembayaran %s berhasil dibatalkan", p.MemberName), agenda)
}

func (h *Handler) BulkPayClass(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	oid, err := primitive.ObjectIDFromHex(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "Format ID agenda tidak valid")
		return
	}

	var body struct {
		Grade      int    `json:"grade"`
		Recorder   string `json:"recorder"`
		WalletType string `json:"walletType"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}

	var agenda models.Agenda
	err = h.agendasCol().FindOne(ctx, bson.M{"_id": oid}).Decode(&agenda)
	if err == mongo.ErrNoDocuments {
		response.Error(w, http.StatusNotFound, "Agenda tidak ditemukan")
		return
	}
	if err != nil {
		response.HandleMongoError(w, err, "Gagal mengambil agenda")
		return
	}

	recorder := strings.TrimSpace(body.Recorder)
	if recorder == "" {
		recorder = "Bendahara OSIS"
	}
	walletType := "cash"
	if body.WalletType == "digital" {
		walletType = "digital"
	}

	today := getTodayDate()
	nowTime := getCurrentTime()
	paidAt := today + " " + nowTime
	paidCount := 0

	for i := range agenda.Participants {
		p := &agenda.Participants[i]
		if p.Grade == body.Grade && !p.IsPaid {
			var txID *string
			if agenda.MergeWithMainKas {
				now := time.Now()
				tx := models.Transaction{
					ID:             primitive.NewObjectID(),
					Type:           "in",
					Title:          fmt.Sprintf("Iuran %s - %s", agenda.Title, p.MemberName),
					Category:       "Iuran Agenda",
					Amount:         agenda.FeeAmount,
					Date:           today,
					Time:           nowTime,
					Recorder:       recorder,
					IconBrand:      "general",
					AllocatedWeeks: []string{},
					WeeksCount:     1,
					WalletType:     walletType,
					Note:           fmt.Sprintf("Pembayaran massal iuran %s Kelas %d", agenda.Title, body.Grade),
					CreatedAt:      now,
					UpdatedAt:      now,
				}
				if _, err := h.transactionsCol().InsertOne(ctx, tx); err == nil {
					s := tx.ID.Hex()
					txID = &s
				}
			}

			p.IsPaid = true
			p.PaidAmount = agenda.FeeAmount
			p.PaidAt = &paidAt
			p.TransactionID = txID
			p.WalletType = walletType
			p.Recorder = recorder
			p.Note = fmt.Sprintf("Pembayaran massal Kelas %d", body.Grade)
			paidCount++
		}
	}

	agenda.UpdatedAt = time.Now()
	_, err = h.agendasCol().UpdateOne(ctx, bson.M{"_id": oid}, bson.M{
		"$set": bson.M{
			"participants": agenda.Participants,
			"updatedAt":    agenda.UpdatedAt,
		},
	})
	if err != nil {
		response.HandleMongoError(w, err, "Gagal menyimpan pembayaran massal agenda")
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"success":   true,
		"message":   fmt.Sprintf("Berhasil melunasi %d siswa Kelas %d", paidCount, body.Grade),
		"paidCount": paidCount,
		"data":      agenda,
	})
}

func (h *Handler) DeleteAgenda(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	oid, err := primitive.ObjectIDFromHex(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "Format ID agenda tidak valid")
		return
	}

	var agenda models.Agenda
	err = h.agendasCol().FindOne(ctx, bson.M{"_id": oid}).Decode(&agenda)
	if err == mongo.ErrNoDocuments {
		response.Error(w, http.StatusNotFound, "Agenda tidak ditemukan")
		return
	}
	if err != nil {
		response.HandleMongoError(w, err, "Gagal mengambil agenda")
		return
	}

	txOIDs := make([]primitive.ObjectID, 0)
	for _, p := range agenda.Participants {
		if p.TransactionID != nil && *p.TransactionID != "" {
			if txOID, err := primitive.ObjectIDFromHex(*p.TransactionID); err == nil {
				txOIDs = append(txOIDs, txOID)
			}
		}
	}
	if len(txOIDs) > 0 {
		_, _ = h.transactionsCol().DeleteMany(ctx, bson.M{"_id": bson.M{"$in": txOIDs}})
	}

	if _, err := h.agendasCol().DeleteOne(ctx, bson.M{"_id": oid}); err != nil {
		response.HandleMongoError(w, err, "Gagal menghapus agenda")
		return
	}

	response.Success(w, http.StatusOK, "Agenda beserta transaksi terkait berhasil dihapus", nil)
}
