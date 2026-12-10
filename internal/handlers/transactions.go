package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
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

var (
	monthRegex     = regexp.MustCompile(`^\d{4}-\d{2}$`)
	dateRegex      = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	kasTitleRegex  = regexp.MustCompile(`Kas OSIS - (.+?)(?:\s*\(\d+\s*Minggu\))?$`)
)

func (h *Handler) GetTransactions(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	q := r.URL.Query()
	txType := q.Get("type")
	category := q.Get("category")
	month := q.Get("month")
	search := strings.TrimSpace(q.Get("search"))

	limit := int64(100)
	if l, err := strconv.ParseInt(q.Get("limit"), 10, 64); err == nil && l > 0 {
		limit = l
	}
	page := int64(1)
	if p, err := strconv.ParseInt(q.Get("page"), 10, 64); err == nil && p > 0 {
		page = p
	}

	filter := bson.M{}
	if txType == "in" || txType == "out" {
		filter["type"] = txType
	}
	if category != "" && category != "all" {
		filter["category"] = category
	}
	if month != "" && monthRegex.MatchString(month) {
		filter["date"] = primitive.Regex{Pattern: "^" + month}
	}
	if search != "" {
		rx := primitive.Regex{Pattern: regexp.QuoteMeta(search), Options: "i"}
		filter["$or"] = bson.A{
			bson.M{"title": rx},
			bson.M{"category": rx},
			bson.M{"recorder": rx},
			bson.M{"note": rx},
		}
	}

	skip := (page - 1) * limit
	opts := options.Find().
		SetSort(bson.D{{Key: "date", Value: -1}, {Key: "createdAt", Value: -1}}).
		SetSkip(skip).
		SetLimit(limit)

	cur, err := h.transactionsCol().Find(ctx, filter, opts)
	if err != nil {
		response.HandleMongoError(w, err, "Gagal mengambil daftar transaksi")
		return
	}
	defer cur.Close(ctx)

	txs := []models.Transaction{}
	if err := cur.All(ctx, &txs); err != nil {
		response.HandleMongoError(w, err, "Gagal membaca daftar transaksi")
		return
	}

	// Populate memberId (name, role)
	memberIDSet := make(map[primitive.ObjectID]struct{})
	for _, tx := range txs {
		if tx.MemberID != nil {
			memberIDSet[*tx.MemberID] = struct{}{}
		}
	}

	memberMap := make(map[primitive.ObjectID]map[string]interface{})
	if len(memberIDSet) > 0 {
		ids := make([]primitive.ObjectID, 0, len(memberIDSet))
		for id := range memberIDSet {
			ids = append(ids, id)
		}
		mCur, err := h.membersCol().Find(ctx, bson.M{"_id": bson.M{"$in": ids}})
		if err == nil {
			defer mCur.Close(ctx)
			var members []models.Member
			if err := mCur.All(ctx, &members); err == nil {
				for _, m := range members {
					memberMap[m.ID] = map[string]interface{}{
						"_id":  m.ID,
						"name": m.Name,
						"role": m.Role,
					}
				}
			}
		}
	}

	populated := make([]models.TransactionPopulated, 0, len(txs))
	for _, tx := range txs {
		var popMember interface{}
		if tx.MemberID != nil {
			if mInfo, ok := memberMap[*tx.MemberID]; ok {
				popMember = mInfo
			} else {
				popMember = tx.MemberID
			}
		}
		weeks := tx.AllocatedWeeks
		if weeks == nil {
			weeks = []string{}
		}
		populated = append(populated, models.TransactionPopulated{
			ID:              tx.ID,
			Type:            tx.Type,
			Title:           tx.Title,
			Category:        tx.Category,
			Amount:          tx.Amount,
			Date:            tx.Date,
			Time:            tx.Time,
			Recorder:        tx.Recorder,
			IconBrand:       tx.IconBrand,
			MemberID:        popMember,
			Period:          tx.Period,
			AllocatedWeeks:  weeks,
			WeeksCount:      tx.WeeksCount,
			Note:            tx.Note,
			WalletType:      tx.WalletType,
			ReceiptImageURL: tx.ReceiptImageURL,
			CreatedAt:       tx.CreatedAt,
			UpdatedAt:       tx.UpdatedAt,
		})
	}

	total, _ := h.transactionsCol().CountDocuments(ctx, filter)

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"message": "Berhasil mengambil daftar transaksi",
		"total":   total,
		"page":    page,
		"limit":   limit,
		"data":    populated,
	})
}

func (h *Handler) CreateTransaction(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	var body struct {
		Type            string   `json:"type"`
		Title           string   `json:"title"`
		Category        string   `json:"category"`
		Amount          float64  `json:"amount"`
		Date            string   `json:"date"`
		Time            string   `json:"time"`
		Recorder        string   `json:"recorder"`
		IconBrand       string   `json:"iconBrand"`
		Note            string   `json:"note"`
		MemberID        string   `json:"memberId"`
		Period          string   `json:"period"`
		AllocatedWeeks  []string `json:"allocatedWeeks"`
		WeeksCount      int      `json:"weeksCount"`
		WalletType      string   `json:"walletType"`
		ReceiptImageURL *string  `json:"receiptImageUrl"`
	}

	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}

	if body.Type != "in" && body.Type != "out" {
		response.Error(w, http.StatusBadRequest, `Tipe transaksi harus "in" (masuk) atau "out" (keluar)`)
		return
	}
	if strings.TrimSpace(body.Title) == "" || strings.TrimSpace(body.Category) == "" || body.Amount <= 0 {
		response.Error(w, http.StatusBadRequest, "Keterangan, kategori, dan nominal (> 0) wajib diisi")
		return
	}
	if body.Date != "" && !dateRegex.MatchString(body.Date) {
		response.Error(w, http.StatusBadRequest, "Format tanggal harus YYYY-MM-DD")
		return
	}

	setting, _ := h.getMainSetting(ctx)
	defaultRecorder := "Bendahara OSIS"
	if setting != nil && setting.TreasurerName != "" {
		defaultRecorder = setting.TreasurerName
	}

	var resolvedMemberID *primitive.ObjectID
	if body.MemberID != "" {
		if oid, err := primitive.ObjectIDFromHex(body.MemberID); err == nil {
			resolvedMemberID = &oid
		}
	}

	resolvedStudentName := ""
	if strings.Contains(body.Title, "Kas OSIS -") {
		if matches := kasTitleRegex.FindStringSubmatch(body.Title); len(matches) > 1 {
			resolvedStudentName = strings.TrimSpace(matches[1])
			if resolvedMemberID == nil && resolvedStudentName != "" {
				var found models.Member
				err := h.membersCol().FindOne(ctx, bson.M{
					"name": primitive.Regex{Pattern: "^" + regexp.QuoteMeta(resolvedStudentName) + "$", Options: "i"},
				}).Decode(&found)
				if err == nil {
					resolvedMemberID = &found.ID
				}
			}
		}
	}

	weeks := body.AllocatedWeeks
	if len(weeks) == 0 && body.Period != "" {
		weeks = []string{body.Period}
	}

	if body.Type == "in" && resolvedMemberID != nil && len(weeks) > 0 {
		var existing models.Transaction
		err := h.transactionsCol().FindOne(ctx, bson.M{
			"type":     "in",
			"memberId": *resolvedMemberID,
			"$or": bson.A{
				bson.M{"allocatedWeeks": bson.M{"$in": weeks}},
				bson.M{"period": bson.M{"$in": weeks}},
			},
		}).Decode(&existing)
		if err == nil {
			label := resolvedStudentName
			if label == "" {
				label = "terkait"
			}
			response.JSON(w, http.StatusConflict, map[string]interface{}{
				"success": false,
				"message": fmt.Sprintf(`Pembayaran ditolak: Siswa "%s" sudah tercatat membayar kas untuk tanggal (%s). Mencegah duplikasi data.`, label, strings.Join(weeks, ", ")),
				"data":    existing,
			})
			return
		}
	}

	txDate := body.Date
	if txDate == "" {
		txDate = getTodayDate()
	}
	txTime := body.Time
	if txTime == "" {
		txTime = getCurrentTime()
	}
	recorder := strings.TrimSpace(body.Recorder)
	if recorder == "" {
		recorder = defaultRecorder
	}
	iconBrand := body.IconBrand
	if iconBrand == "" {
		iconBrand = "general"
	}
	walletType := "cash"
	if body.WalletType == "digital" {
		walletType = "digital"
	}
	weeksCount := body.WeeksCount
	if weeksCount <= 0 {
		weeksCount = 1
	}

	var periodPtr *string
	if body.Period != "" {
		p := body.Period
		periodPtr = &p
	} else if len(body.AllocatedWeeks) > 0 {
		p := body.AllocatedWeeks[0]
		periodPtr = &p
	}

	allocWeeks := body.AllocatedWeeks
	if allocWeeks == nil {
		allocWeeks = []string{}
	}

	now := time.Now()
	tx := models.Transaction{
		ID:              primitive.NewObjectID(),
		Type:            body.Type,
		Title:           strings.TrimSpace(body.Title),
		Category:        strings.TrimSpace(body.Category),
		Amount:          body.Amount,
		Date:            txDate,
		Time:            txTime,
		Recorder:        recorder,
		IconBrand:       iconBrand,
		MemberID:        resolvedMemberID,
		Period:          periodPtr,
		AllocatedWeeks:  allocWeeks,
		WeeksCount:      weeksCount,
		Note:            strings.TrimSpace(body.Note),
		WalletType:      walletType,
		ReceiptImageURL: body.ReceiptImageURL,
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	if _, err := h.transactionsCol().InsertOne(ctx, tx); err != nil {
		response.HandleMongoError(w, err, "Gagal menyimpan transaksi")
		return
	}

	response.Success(w, http.StatusCreated, "Transaksi berhasil disimpan", tx)
}

func (h *Handler) CreateKasPayment(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	var body struct {
		MemberID string  `json:"memberId"`
		Period   string  `json:"period"`
		Amount   float64 `json:"amount"`
		Note     string  `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}

	if body.MemberID == "" || body.Period == "" || body.Amount == 0 {
		response.Error(w, http.StatusBadRequest, "memberId, period (YYYY-MM), dan amount wajib diisi")
		return
	}
	if body.Amount <= 0 {
		response.Error(w, http.StatusBadRequest, "Nominal pembayaran kas harus lebih besar dari 0")
		return
	}

	memberOID, err := primitive.ObjectIDFromHex(body.MemberID)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "Format ID tidak valid: "+body.MemberID)
		return
	}

	var member models.Member
	err = h.membersCol().FindOne(ctx, bson.M{"_id": memberOID, "isActive": true}).Decode(&member)
	if err == mongo.ErrNoDocuments {
		response.Error(w, http.StatusNotFound, "Data anggota tidak ditemukan atau sudah tidak aktif")
		return
	}
	if err != nil {
		response.HandleMongoError(w, err, "Gagal memeriksa data anggota")
		return
	}

	var existing models.Transaction
	err = h.transactionsCol().FindOne(ctx, bson.M{
		"memberId": memberOID,
		"period":   body.Period,
		"type":     "in",
	}).Decode(&existing)
	if err == nil {
		response.Error(w, http.StatusBadRequest, fmt.Sprintf("Anggota %s sudah tercatat lunas pada periode %s.", member.Name, body.Period))
		return
	}

	setting, _ := h.getMainSetting(ctx)
	recorder := "Bendahara OSIS"
	if setting != nil && setting.TreasurerName != "" {
		recorder = setting.TreasurerName
	}

	now := time.Now()
	period := body.Period
	tx := models.Transaction{
		ID:             primitive.NewObjectID(),
		Type:           "in",
		Title:          fmt.Sprintf("Kas OSIS - %s (%s)", member.Name, period),
		Category:       "Kas Anggota",
		Amount:         body.Amount,
		Date:           getTodayDate(),
		Time:           getCurrentTime(),
		Recorder:       recorder,
		IconBrand:      "kas",
		MemberID:       &member.ID,
		Period:         &period,
		AllocatedWeeks: []string{},
		WeeksCount:     1,
		Note:           strings.TrimSpace(body.Note),
		WalletType:     "cash",
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if _, err := h.transactionsCol().InsertOne(ctx, tx); err != nil {
		response.HandleMongoError(w, err, "Gagal menyimpan pembayaran kas")
		return
	}

	response.Success(w, http.StatusCreated, fmt.Sprintf("Pembayaran kas %s untuk periode %s berhasil disimpan", member.Name, period), tx)
}

func (h *Handler) CreateBulkKasPayment(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	var body struct {
		Period string  `json:"period"`
		Amount float64 `json:"amount"`
		Note   string  `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}

	if body.Period == "" || body.Amount == 0 {
		response.Error(w, http.StatusBadRequest, "period (YYYY-MM) dan amount wajib diisi")
		return
	}
	if body.Amount <= 0 {
		response.Error(w, http.StatusBadRequest, "Nominal pembayaran massal harus lebih dari 0")
		return
	}

	cur, err := h.membersCol().Find(ctx, bson.M{"isActive": true})
	if err != nil {
		response.HandleMongoError(w, err, "Gagal mengambil data anggota")
		return
	}
	defer cur.Close(ctx)

	var activeMembers []models.Member
	if err := cur.All(ctx, &activeMembers); err != nil {
		response.HandleMongoError(w, err, "Gagal membaca data anggota")
		return
	}
	if len(activeMembers) == 0 {
		response.Error(w, http.StatusBadRequest, "Belum ada anggota aktif untuk dilakukan pembayaran massal")
		return
	}

	memberIDs := make([]primitive.ObjectID, 0, len(activeMembers))
	for _, m := range activeMembers {
		memberIDs = append(memberIDs, m.ID)
	}

	paidCur, err := h.transactionsCol().Find(ctx, bson.M{
		"memberId": bson.M{"$in": memberIDs},
		"period":   body.Period,
		"type":     "in",
	})
	paidSet := make(map[string]bool)
	if err == nil {
		defer paidCur.Close(ctx)
		var paidTxs []models.Transaction
		if err := paidCur.All(ctx, &paidTxs); err == nil {
			for _, t := range paidTxs {
				if t.MemberID != nil {
					paidSet[t.MemberID.Hex()] = true
				}
			}
		}
	}

	unpaid := []models.Member{}
	for _, m := range activeMembers {
		if !paidSet[m.ID.Hex()] {
			unpaid = append(unpaid, m)
		}
	}

	if len(unpaid) == 0 {
		response.Success(w, http.StatusOK, fmt.Sprintf("Seluruh anggota sudah lunas pada periode %s. Tidak ada transaksi baru dibuat.", body.Period), map[string]interface{}{
			"count":  0,
			"period": body.Period,
		})
		return
	}

	setting, _ := h.getMainSetting(ctx)
	recorder := "Bendahara OSIS"
	if setting != nil && setting.TreasurerName != "" {
		recorder = setting.TreasurerName
	}

	note := strings.TrimSpace(body.Note)
	if note == "" {
		note = "Pembayaran massal kas OSIS"
	}

	today := getTodayDate()
	nowTime := getCurrentTime()
	now := time.Now()
	period := body.Period

	docs := make([]interface{}, 0, len(unpaid))
	insertedTxs := make([]models.Transaction, 0, len(unpaid))

	for _, m := range unpaid {
		mID := m.ID
		tx := models.Transaction{
			ID:             primitive.NewObjectID(),
			Type:           "in",
			Title:          fmt.Sprintf("Kas OSIS - %s (%s)", m.Name, period),
			Category:       "Kas Anggota",
			Amount:         body.Amount,
			Date:           today,
			Time:           nowTime,
			Recorder:       recorder,
			IconBrand:      "kas",
			MemberID:       &mID,
			Period:         &period,
			AllocatedWeeks: []string{},
			WeeksCount:     1,
			Note:           note,
			WalletType:     "cash",
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		docs = append(docs, tx)
		insertedTxs = append(insertedTxs, tx)
	}

	if _, err := h.transactionsCol().InsertMany(ctx, docs); err != nil {
		response.HandleMongoError(w, err, "Gagal menyimpan pembayaran massal")
		return
	}

	response.Success(w, http.StatusCreated, fmt.Sprintf("Berhasil mencatat pembayaran kas massal untuk %d anggota", len(insertedTxs)), map[string]interface{}{
		"count":          len(insertedTxs),
		"period":         period,
		"totalCollected": float64(len(insertedTxs)) * body.Amount,
		"transactions":   insertedTxs,
	})
}

func (h *Handler) UpdateTransaction(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	idStr := chi.URLParam(r, "id")
	oid, err := primitive.ObjectIDFromHex(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "Format ID tidak valid: "+idStr)
		return
	}

	var body struct {
		Title           *string  `json:"title"`
		Category        *string  `json:"category"`
		Amount          *float64 `json:"amount"`
		Date            *string  `json:"date"`
		Time            *string  `json:"time"`
		Recorder        *string  `json:"recorder"`
		Note            *string  `json:"note"`
		WalletType      *string  `json:"walletType"`
		ReceiptImageURL *string  `json:"receiptImageUrl"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}

	updates := bson.M{"updatedAt": time.Now()}
	if body.Title != nil {
		updates["title"] = strings.TrimSpace(*body.Title)
	}
	if body.Category != nil {
		updates["category"] = strings.TrimSpace(*body.Category)
	}
	if body.Amount != nil {
		if *body.Amount <= 0 {
			response.Error(w, http.StatusBadRequest, "Nominal transaksi harus lebih dari 0")
			return
		}
		updates["amount"] = *body.Amount
	}
	if body.Date != nil {
		if !dateRegex.MatchString(*body.Date) {
			response.Error(w, http.StatusBadRequest, "Format tanggal harus YYYY-MM-DD")
			return
		}
		updates["date"] = *body.Date
	}
	if body.Time != nil {
		updates["time"] = *body.Time
	}
	if body.Recorder != nil {
		updates["recorder"] = strings.TrimSpace(*body.Recorder)
	}
	if body.Note != nil {
		updates["note"] = strings.TrimSpace(*body.Note)
	}
	if body.WalletType != nil {
		updates["walletType"] = *body.WalletType
	}
	if body.ReceiptImageURL != nil {
		updates["receiptImageUrl"] = *body.ReceiptImageURL
	}

	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	var updated models.Transaction
	err = h.transactionsCol().FindOneAndUpdate(ctx, bson.M{"_id": oid}, bson.M{"$set": updates}, opts).Decode(&updated)
	if err == mongo.ErrNoDocuments {
		response.Error(w, http.StatusNotFound, "Transaksi tidak ditemukan")
		return
	}
	if err != nil {
		response.HandleMongoError(w, err, "Gagal memperbarui transaksi")
		return
	}

	response.Success(w, http.StatusOK, "Transaksi berhasil diperbarui", updated)
}

func (h *Handler) DeleteTransaction(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	idStr := chi.URLParam(r, "id")
	oid, err := primitive.ObjectIDFromHex(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "Format ID tidak valid: "+idStr)
		return
	}

	var deleted models.Transaction
	err = h.transactionsCol().FindOneAndDelete(ctx, bson.M{"_id": oid}).Decode(&deleted)
	if err == mongo.ErrNoDocuments {
		response.Error(w, http.StatusNotFound, "Transaksi tidak ditemukan")
		return
	}
	if err != nil {
		response.HandleMongoError(w, err, "Gagal menghapus transaksi")
		return
	}

	response.Success(w, http.StatusOK, "Transaksi berhasil dihapus. Saldo dan status kas terkait telah diperbarui.", map[string]interface{}{
		"id":     deleted.ID,
		"type":   deleted.Type,
		"amount": deleted.Amount,
	})
}

func (h *Handler) DeleteAllTransactions(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	res, err := h.transactionsCol().DeleteMany(ctx, bson.M{})
	if err != nil {
		response.HandleMongoError(w, err, "Gagal menghapus seluruh transaksi")
		return
	}

	response.Success(w, http.StatusOK, fmt.Sprintf("Seluruh transaksi kas berhasil dihapus (%d transaksi).", res.DeletedCount), map[string]interface{}{
		"deletedCount": res.DeletedCount,
	})
}
