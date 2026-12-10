package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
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

func (h *Handler) GetMembers(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	period := r.URL.Query().Get("period")
	search := strings.TrimSpace(r.URL.Query().Get("search"))

	if period == "" {
		setting, err := h.getMainSetting(ctx)
		if err == nil && setting != nil && setting.ActivePeriod != "" {
			period = setting.ActivePeriod
		} else {
			period = "2026-10"
		}
	}

	filter := bson.M{"isActive": true}
	if search != "" {
		regex := primitive.Regex{Pattern: regexp.QuoteMeta(search), Options: "i"}
		filter["$or"] = bson.A{
			bson.M{"name": regex},
			bson.M{"nickname": regex},
			bson.M{"role": regex},
			bson.M{"className": regex},
		}
	}

	cur, err := h.membersCol().Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "createdAt", Value: 1}}))
	if err != nil {
		response.HandleMongoError(w, err, "Gagal mengambil daftar anggota")
		return
	}
	defer cur.Close(ctx)

	members := []models.Member{}
	if err := cur.All(ctx, &members); err != nil {
		response.HandleMongoError(w, err, "Gagal membaca data anggota")
		return
	}

	memberIDs := make([]primitive.ObjectID, 0, len(members))
	for _, m := range members {
		memberIDs = append(memberIDs, m.ID)
	}

	txMap := make(map[string]models.Transaction)
	if len(memberIDs) > 0 {
		txCur, err := h.transactionsCol().Find(ctx, bson.M{
			"memberId": bson.M{"$in": memberIDs},
			"period":   period,
			"type":     "in",
		})
		if err == nil {
			defer txCur.Close(ctx)
			var txs []models.Transaction
			if err := txCur.All(ctx, &txs); err == nil {
				for _, tx := range txs {
					if tx.MemberID != nil {
						txMap[tx.MemberID.Hex()] = tx
					}
				}
			}
		}
	}

	result := make([]models.MemberWithStatus, 0, len(members))
	paidCount := 0
	for _, m := range members {
		item := models.MemberWithStatus{Member: m}
		if tx, ok := txMap[m.ID.Hex()]; ok {
			item.IsPaid = true
			item.PaidAmount = tx.Amount
			txID := tx.ID
			item.PaidTransactionID = &txID
			paidDate := tx.Date
			item.PaidDate = &paidDate
			paidCount++
		}
		result = append(result, item)
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"success":     true,
		"message":     fmt.Sprintf("Daftar anggota untuk periode %s", period),
		"period":      period,
		"total":       len(result),
		"count":       len(result),
		"paidCount":   paidCount,
		"unpaidCount": len(result) - paidCount,
		"data":        result,
	})
}

func (h *Handler) GetMemberByID(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	idStr := chi.URLParam(r, "id")
	oid, err := primitive.ObjectIDFromHex(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "Format ID tidak valid: "+idStr)
		return
	}

	var member models.Member
	err = h.membersCol().FindOne(ctx, bson.M{"_id": oid}).Decode(&member)
	if err == mongo.ErrNoDocuments {
		response.Error(w, http.StatusNotFound, "Anggota tidak ditemukan")
		return
	}
	if err != nil {
		response.HandleMongoError(w, err, "Gagal mengambil data anggota")
		return
	}

	opts := options.Find().SetSort(bson.D{{Key: "date", Value: -1}, {Key: "createdAt", Value: -1}})
	cur, err := h.transactionsCol().Find(ctx, bson.M{"memberId": oid, "type": "in"}, opts)
	kasHistory := []models.Transaction{}
	if err == nil {
		defer cur.Close(ctx)
		_ = cur.All(ctx, &kasHistory)
	}

	response.Success(w, http.StatusOK, "Detail data anggota berhasil diambil", map[string]interface{}{
		"_id":        member.ID,
		"name":       member.Name,
		"nickname":   member.Nickname,
		"role":       member.Role,
		"className":  member.ClassName,
		"isActive":   member.IsActive,
		"createdAt":  member.CreatedAt,
		"updatedAt":  member.UpdatedAt,
		"kasHistory": kasHistory,
	})
}

func (h *Handler) CreateMember(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var body struct {
		Name      string `json:"name"`
		Nickname  string `json:"nickname"`
		Role      string `json:"role"`
		ClassName string `json:"className"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}

	cleanName := collapseSpaces(body.Name)
	if cleanName == "" {
		response.Error(w, http.StatusBadRequest, "Nama anggota wajib diisi")
		return
	}

	var existing models.Member
	err := h.membersCol().FindOne(ctx, bson.M{
		"name":     primitive.Regex{Pattern: "^" + regexp.QuoteMeta(cleanName) + "$", Options: "i"},
		"isActive": true,
	}).Decode(&existing)
	if err == nil {
		response.Error(w, http.StatusBadRequest, fmt.Sprintf(`Anggota dengan nama "%s" sudah terdaftar di database.`, cleanName))
		return
	}

	role := strings.TrimSpace(body.Role)
	if role == "" {
		role = "Anggota OSIS"
	}
	now := time.Now()
	member := models.Member{
		ID:        primitive.NewObjectID(),
		Name:      toTitleCase(cleanName),
		Nickname:  collapseSpaces(body.Nickname),
		Role:      role,
		ClassName: strings.TrimSpace(body.ClassName),
		IsActive:  true,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if _, err := h.membersCol().InsertOne(ctx, member); err != nil {
		response.HandleMongoError(w, err, "Gagal menambahkan anggota")
		return
	}

	response.Success(w, http.StatusCreated, "Anggota OSIS berhasil ditambahkan", member)
}

func (h *Handler) BulkCreateMembers(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	var body struct {
		Members []struct {
			Name      string `json:"name"`
			Nickname  string `json:"nickname"`
			ClassName string `json:"className"`
			Role      string `json:"role"`
		} `json:"members"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Members) == 0 {
		response.Error(w, http.StatusBadRequest, "Daftar anggota (array) wajib disediakan")
		return
	}

	inserted := []models.Member{}
	skipped := []string{}

	for _, item := range body.Members {
		trimmedName := collapseSpaces(item.Name)
		if trimmedName == "" {
			continue
		}
		trimmedNickname := collapseSpaces(item.Nickname)
		trimmedClass := strings.TrimSpace(item.ClassName)
		trimmedRole := strings.TrimSpace(item.Role)
		if trimmedRole == "" {
			trimmedRole = "Anggota OSIS"
		}

		var existing models.Member
		err := h.membersCol().FindOne(ctx, bson.M{
			"name":     primitive.Regex{Pattern: "^" + regexp.QuoteMeta(trimmedName) + "$", Options: "i"},
			"isActive": true,
		}).Decode(&existing)

		if err == nil {
			updates := bson.M{}
			if trimmedClass != "" && existing.ClassName == "" {
				updates["className"] = trimmedClass
			}
			if trimmedNickname != "" && existing.Nickname == "" {
				updates["nickname"] = trimmedNickname
			}
			if len(updates) > 0 {
				updates["updatedAt"] = time.Now()
				_, _ = h.membersCol().UpdateOne(ctx, bson.M{"_id": existing.ID}, bson.M{"$set": updates})
			}
			skipped = append(skipped, trimmedName)
		} else {
			now := time.Now()
			m := models.Member{
				ID:        primitive.NewObjectID(),
				Name:      toTitleCase(trimmedName),
				Nickname:  trimmedNickname,
				ClassName: trimmedClass,
				Role:      trimmedRole,
				IsActive:  true,
				CreatedAt: now,
				UpdatedAt: now,
			}
			if _, err := h.membersCol().InsertOne(ctx, m); err == nil {
				inserted = append(inserted, m)
			}
		}
	}

	msg := fmt.Sprintf("Berhasil mengimpor %d anggota baru", len(inserted))
	if len(skipped) > 0 {
		msg += fmt.Sprintf(" (%d dilewati)", len(skipped))
	}

	response.JSON(w, http.StatusCreated, map[string]interface{}{
		"success":      true,
		"message":      msg,
		"count":        len(inserted),
		"skippedCount": len(skipped),
		"data":         inserted,
	})
}

func (h *Handler) UpdateMember(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	idStr := chi.URLParam(r, "id")
	oid, err := primitive.ObjectIDFromHex(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "Format ID tidak valid: "+idStr)
		return
	}

	var body struct {
		Name      *string `json:"name"`
		Nickname  *string `json:"nickname"`
		Role      *string `json:"role"`
		ClassName *string `json:"className"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}

	updates := bson.M{"updatedAt": time.Now()}
	if body.Name != nil && strings.TrimSpace(*body.Name) != "" {
		updates["name"] = toTitleCase(*body.Name)
	}
	if body.Nickname != nil {
		updates["nickname"] = collapseSpaces(*body.Nickname)
	}
	if body.Role != nil && strings.TrimSpace(*body.Role) != "" {
		updates["role"] = strings.TrimSpace(*body.Role)
	}
	if body.ClassName != nil {
		updates["className"] = strings.TrimSpace(*body.ClassName)
	}

	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	var updated models.Member
	err = h.membersCol().FindOneAndUpdate(ctx, bson.M{"_id": oid}, bson.M{"$set": updates}, opts).Decode(&updated)
	if err == mongo.ErrNoDocuments {
		response.Error(w, http.StatusNotFound, "Anggota tidak ditemukan")
		return
	}
	if err != nil {
		response.HandleMongoError(w, err, "Gagal memperbarui anggota")
		return
	}

	response.Success(w, http.StatusOK, "Data anggota berhasil diperbarui", updated)
}

func (h *Handler) DeleteMember(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	idStr := chi.URLParam(r, "id")
	oid, err := primitive.ObjectIDFromHex(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "Format ID tidak valid: "+idStr)
		return
	}

	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	var updated models.Member
	err = h.membersCol().FindOneAndUpdate(
		ctx,
		bson.M{"_id": oid},
		bson.M{"$set": bson.M{"isActive": false, "updatedAt": time.Now()}},
		opts,
	).Decode(&updated)
	if err == mongo.ErrNoDocuments {
		response.Error(w, http.StatusNotFound, "Anggota tidak ditemukan")
		return
	}
	if err != nil {
		response.HandleMongoError(w, err, "Gagal menonaktifkan anggota")
		return
	}

	response.Success(w, http.StatusOK, fmt.Sprintf("Anggota %s berhasil dinonaktifkan", updated.Name), nil)
}
