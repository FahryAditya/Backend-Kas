package handlers

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"kas-osis-backend/internal/models"
	"kas-osis-backend/internal/response"

	"github.com/go-chi/chi/v5"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

var midtransHTTPClient = &http.Client{Timeout: 15 * time.Second}

func callMidtransAPI(ctx context.Context, endpoint, method string, body interface{}, serverKey, customHost string, isProd bool) (int, map[string]interface{}, error) {
	host := customHost
	if host == "" {
		if isProd {
			host = "api.midtrans.com"
		} else {
			host = "api.sandbox.midtrans.com"
		}
	}

	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		reqBody = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, "https://"+host+endpoint, reqBody)
	if err != nil {
		return 0, nil, err
	}

	auth := base64.StdEncoding.EncodeToString([]byte(serverKey + ":"))
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Basic "+auth)

	resp, err := midtransHTTPClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, err
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return resp.StatusCode, map[string]interface{}{"raw": string(raw)}, nil
	}
	return resp.StatusCode, parsed, nil
}

func randomSuffix(n int) string {
	const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%04d", time.Now().UnixNano()%10000)
	}
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)]
	}
	return string(b)
}

func (h *Handler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	var body struct {
		MemberID       string   `json:"memberId"`
		AllocatedWeeks []string `json:"allocatedWeeks"`
		Period         string   `json:"period"`
		Amount         float64  `json:"amount"`
		AdminFee       float64  `json:"adminFee"`
		PaymentType    string   `json:"paymentType"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}

	if body.MemberID == "" || len(body.AllocatedWeeks) == 0 {
		response.Error(w, http.StatusBadRequest, "Data memberId dan allocatedWeeks (daftar tanggal Kamis) wajib disertakan.")
		return
	}

	memberOID, err := primitive.ObjectIDFromHex(body.MemberID)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "Format ID anggota tidak valid.")
		return
	}

	var member models.Member
	err = h.membersCol().FindOne(ctx, bson.M{"_id": memberOID}).Decode(&member)
	if err == mongo.ErrNoDocuments {
		response.Error(w, http.StatusNotFound, "Data anggota tidak ditemukan.")
		return
	}
	if err != nil {
		response.HandleMongoError(w, err, "Gagal mengambil data anggota")
		return
	}

	// Cek apakah minggu yang dipilih sudah pernah dibayar
	cur, err := h.transactionsCol().Find(ctx, bson.M{
		"memberId":       member.ID,
		"isVoid":         bson.M{"$ne": true},
		"allocatedWeeks": bson.M{"$in": body.AllocatedWeeks},
	})
	if err == nil {
		defer cur.Close(ctx)
		var existing []models.Transaction
		if err := cur.All(ctx, &existing); err == nil && len(existing) > 0 {
			weekSet := make(map[string]bool)
			for _, w := range body.AllocatedWeeks {
				weekSet[w] = true
			}
			alreadyPaid := []string{}
			seen := make(map[string]bool)
			for _, t := range existing {
				for _, w := range t.AllocatedWeeks {
					if weekSet[w] && !seen[w] {
						seen[w] = true
						alreadyPaid = append(alreadyPaid, w)
					}
				}
			}
			response.Error(w, http.StatusConflict, fmt.Sprintf(`Pembayaran ditolak: Siswa "%s" sudah membayar kas untuk tanggal (%s).`, member.Name, strings.Join(alreadyPaid, ", ")))
			return
		}
	}

	paymentType := body.PaymentType
	if paymentType == "" {
		paymentType = "qris"
	}

	orderID := fmt.Sprintf("KAS-%d-%s", time.Now().UnixMilli(), randomSuffix(4))
	totalAmount := body.Amount + body.AdminFee
	expiredAt := time.Now().Add(15 * time.Minute)

	var qrCodeURL, qrString, deeplinkURL *string
	var pgResponse interface{}

	serverKey := strings.TrimSpace(h.Cfg.MidtransServerKey)
	if serverKey != "" {
		itemDetails := []map[string]interface{}{
			{
				"id":       fmt.Sprintf("KAS-%dW", len(body.AllocatedWeeks)),
				"price":    totalAmount,
				"quantity": 1,
				"name":     fmt.Sprintf("Kas OSIS - %s (%d Minggu)", member.Name, len(body.AllocatedWeeks)),
			},
		}
		customerDetails := map[string]interface{}{
			"first_name": member.Name,
			"notes":      member.Role,
		}
		midtransPayload := map[string]interface{}{
			"transaction_details": map[string]interface{}{
				"order_id":     orderID,
				"gross_amount": totalAmount,
			},
			"item_details":     itemDetails,
			"customer_details": customerDetails,
		}
		if paymentType == "gopay" {
			midtransPayload["payment_type"] = "gopay"
			midtransPayload["gopay"] = map[string]interface{}{
				"enable_callback": true,
				"callback_url":    "uangkas://payment/finish",
			}
		} else {
			midtransPayload["payment_type"] = "qris"
			midtransPayload["qris"] = map[string]interface{}{"acquirer": "gopay"}
		}

		_, mtData, mtErr := callMidtransAPI(ctx, "/v2/charge", http.MethodPost, midtransPayload, serverKey, "", h.Cfg.MidtransIsProduction)
		if mtErr != nil {
			log.Printf("Gagal menghubungi Midtrans API: %v", mtErr)
		} else if mtData != nil {
			pgResponse = mtData
			if actions, ok := mtData["actions"].([]interface{}); ok {
				for _, a := range actions {
					if act, ok := a.(map[string]interface{}); ok {
						name, _ := act["name"].(string)
						actURL, _ := act["url"].(string)
						if name == "generate-qr-code" && actURL != "" {
							qrCodeURL = &actURL
						}
						if name == "deeplink-redirect" && actURL != "" {
							deeplinkURL = &actURL
						}
					}
				}
			}
			if qs, ok := mtData["qr_string"].(string); ok && qs != "" {
				qrString = &qs
			}
		}

		if qrCodeURL == nil && qrString == nil {
			snapHost := "app.sandbox.midtrans.com"
			if h.Cfg.MidtransIsProduction {
				snapHost = "app.midtrans.com"
			}
			snapPayload := map[string]interface{}{
				"transaction_details": midtransPayload["transaction_details"],
				"item_details":        itemDetails,
				"customer_details":    customerDetails,
			}
			_, snapData, snapErr := callMidtransAPI(ctx, "/snap/v1/transactions", http.MethodPost, snapPayload, serverKey, snapHost, h.Cfg.MidtransIsProduction)
			if snapErr == nil && snapData != nil {
				if redir, ok := snapData["redirect_url"].(string); ok && redir != "" {
					deeplinkURL = &redir
					qrURL := fmt.Sprintf("https://api.qrserver.com/v1/create-qr-code/?size=300x300&margin=10&data=%s", url.QueryEscape(redir))
					qrCodeURL = &qrURL
					pgResponse = snapData
				}
			}
		}
	}

	if qrString == nil && paymentType != "gopay" {
		fallbackQR := fmt.Sprintf("00020101021226600016ID.CO.QRIS.WWW01189360099900000000000215%s51450015ID.OR.OSIS.SKAR0215%s520458125303360540%.0f5802ID5913OSIS SKARLAKES6009BALIKPAPAN6304ABCD", orderID, member.ID.Hex(), totalAmount)
		qrString = &fallbackQR
	}
	if qrCodeURL == nil && qrString != nil {
		u := fmt.Sprintf("https://api.qrserver.com/v1/create-qr-code/?size=300x300&margin=10&data=%s", url.QueryEscape(*qrString))
		qrCodeURL = &u
	}
	if deeplinkURL == nil && qrString != nil {
		u := fmt.Sprintf("https://link.dana.id/m/qris?data=%s", url.QueryEscape(*qrString))
		deeplinkURL = &u
	}

	period := body.Period
	if period == "" && len(body.AllocatedWeeks[0]) >= 7 {
		period = body.AllocatedWeeks[0][:7]
	}

	now := time.Now()
	newOrder := models.PaymentOrder{
		ID:                     primitive.NewObjectID(),
		OrderID:                orderID,
		MemberID:               member.ID,
		MemberName:             member.Name,
		MemberRole:             member.Role,
		AllocatedWeeks:         body.AllocatedWeeks,
		Period:                 period,
		Amount:                 body.Amount,
		AdminFee:               body.AdminFee,
		TotalAmount:            totalAmount,
		PaymentType:            paymentType,
		QRCodeURL:              qrCodeURL,
		QRString:               qrString,
		DeeplinkURL:            deeplinkURL,
		Status:                 "pending",
		PaymentGatewayResponse: pgResponse,
		ExpiredAt:              expiredAt,
		CreatedAt:              now,
		UpdatedAt:              now,
	}

	if _, err := h.paymentOrdersCol().InsertOne(ctx, newOrder); err != nil {
		response.HandleMongoError(w, err, "Gagal membuat order pembayaran QRIS.")
		return
	}

	response.Success(w, http.StatusCreated, "Order pembayaran QRIS berhasil dibuat.", newOrder)
}

func (h *Handler) GetOrderStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	orderID := chi.URLParam(r, "orderId")
	var order models.PaymentOrder
	err := h.paymentOrdersCol().FindOne(ctx, bson.M{"orderId": orderID}).Decode(&order)
	if err == mongo.ErrNoDocuments {
		response.Error(w, http.StatusNotFound, "Order pembayaran tidak ditemukan.")
		return
	}
	if err != nil {
		response.HandleMongoError(w, err, "Gagal memeriksa status pembayaran.")
		return
	}

	if order.Status == "pending" && time.Now().After(order.ExpiredAt) {
		order.Status = "expired"
		order.UpdatedAt = time.Now()
		_, _ = h.paymentOrdersCol().UpdateOne(ctx, bson.M{"_id": order.ID}, bson.M{"$set": bson.M{"status": "expired", "updatedAt": order.UpdatedAt}})
		response.JSON(w, http.StatusOK, map[string]interface{}{"success": true, "data": order})
		return
	}

	serverKey := strings.TrimSpace(h.Cfg.MidtransServerKey)
	if order.Status == "pending" && serverKey != "" {
		_, mtData, mtErr := callMidtransAPI(ctx, fmt.Sprintf("/v2/%s/status", orderID), http.MethodGet, nil, serverKey, "", h.Cfg.MidtransIsProduction)
		if mtErr == nil && mtData != nil {
			txStatus, _ := mtData["transaction_status"].(string)
			if txStatus == "settlement" || txStatus == "capture" {
				now := time.Now()
				order.Status = "paid"
				order.PaidAt = &now
				order.UpdatedAt = now
				_, _ = h.paymentOrdersCol().UpdateOne(ctx, bson.M{"_id": order.ID}, bson.M{"$set": bson.M{"status": "paid", "paidAt": now, "updatedAt": now}})
				_, _ = h.createKasTransactionFromOrder(ctx, &order)
			} else if txStatus == "expire" || txStatus == "cancel" {
				order.Status = "expired"
				order.UpdatedAt = time.Now()
				_, _ = h.paymentOrdersCol().UpdateOne(ctx, bson.M{"_id": order.ID}, bson.M{"$set": bson.M{"status": "expired", "updatedAt": order.UpdatedAt}})
			}
		}
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"data":    order,
	})
}

func (h *Handler) HandleWebhook(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	var notification map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&notification); err != nil {
		response.JSON(w, http.StatusOK, map[string]interface{}{"success": true, "message": "Midtrans test notification successfully received and acknowledged"})
		return
	}

	orderID, _ := notification["order_id"].(string)
	statusCode, _ := notification["status_code"].(string)
	grossAmount, _ := notification["gross_amount"].(string)
	signatureKey, _ := notification["signature_key"].(string)
	txStatus, _ := notification["transaction_status"].(string)

	if orderID == "" || strings.Contains(strings.ToLower(orderID), "test") {
		response.JSON(w, http.StatusOK, map[string]interface{}{
			"success": true,
			"message": "Midtrans test notification successfully received and acknowledged",
		})
		return
	}

	serverKey := strings.TrimSpace(h.Cfg.MidtransServerKey)
	if serverKey != "" && signatureKey != "" && grossAmount != "" && statusCode != "" {
		sum := sha512.Sum512([]byte(orderID + statusCode + grossAmount + serverKey))
		if hex.EncodeToString(sum[:]) != signatureKey {
			log.Printf("Webhook signature mismatch for order: %s", orderID)
		}
	}

	var order models.PaymentOrder
	err := h.paymentOrdersCol().FindOne(ctx, bson.M{"orderId": orderID}).Decode(&order)
	if err != nil {
		response.JSON(w, http.StatusOK, map[string]interface{}{
			"success": true,
			"message": fmt.Sprintf("Order %s tidak ditemukan di sistem lokal, diabaikan.", orderID),
		})
		return
	}

	if txStatus == "settlement" || txStatus == "capture" {
		if order.Status != "paid" {
			now := time.Now()
			order.Status = "paid"
			order.PaidAt = &now
			order.PaymentGatewayResponse = notification
			order.UpdatedAt = now
			_, _ = h.paymentOrdersCol().UpdateOne(ctx, bson.M{"_id": order.ID}, bson.M{
				"$set": bson.M{
					"status":                 "paid",
					"paidAt":                 now,
					"paymentGatewayResponse": notification,
					"updatedAt":              now,
				},
			})
			_, _ = h.createKasTransactionFromOrder(ctx, &order)
		}
	} else if txStatus == "expire" {
		_, _ = h.paymentOrdersCol().UpdateOne(ctx, bson.M{"_id": order.ID}, bson.M{"$set": bson.M{"status": "expired", "updatedAt": time.Now()}})
	} else if txStatus == "cancel" {
		_, _ = h.paymentOrdersCol().UpdateOne(ctx, bson.M{"_id": order.ID}, bson.M{"$set": bson.M{"status": "cancelled", "updatedAt": time.Now()}})
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{"success": true, "message": "Webhook diproses"})
}

func (h *Handler) SimulatePayment(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	orderID := chi.URLParam(r, "orderId")
	var order models.PaymentOrder
	err := h.paymentOrdersCol().FindOne(ctx, bson.M{"orderId": orderID}).Decode(&order)
	if err == mongo.ErrNoDocuments {
		response.Error(w, http.StatusNotFound, "Order tidak ditemukan.")
		return
	}
	if err != nil {
		response.HandleMongoError(w, err, "Gagal melakukan simulasi pembayaran.")
		return
	}

	if order.Status == "paid" {
		response.Success(w, http.StatusOK, "Order sudah lunas sebelumnya.", order)
		return
	}

	now := time.Now()
	order.Status = "paid"
	order.PaidAt = &now
	order.UpdatedAt = now
	_, _ = h.paymentOrdersCol().UpdateOne(ctx, bson.M{"_id": order.ID}, bson.M{
		"$set": bson.M{"status": "paid", "paidAt": now, "updatedAt": now},
	})

	createdTx, err := h.createKasTransactionFromOrder(ctx, &order)
	if err != nil {
		response.HandleMongoError(w, err, "Order lunas namun gagal membuat transaksi kas.")
		return
	}

	response.Success(w, http.StatusOK, "Simulasi pembayaran berhasil! Kas otomatis tercatat.", map[string]interface{}{
		"order":       order,
		"transaction": createdTx,
	})
}

func (h *Handler) createKasTransactionFromOrder(ctx context.Context, order *models.PaymentOrder) (*models.Transaction, error) {
	if order.TransactionID != nil && *order.TransactionID != "" {
		if oid, err := primitive.ObjectIDFromHex(*order.TransactionID); err == nil {
			var existing models.Transaction
			if err := h.transactionsCol().FindOne(ctx, bson.M{"_id": oid}).Decode(&existing); err == nil {
				return &existing, nil
			}
		}
	}

	var existingByOrder models.Transaction
	err := h.transactionsCol().FindOne(ctx, bson.M{
		"memberId": order.MemberID,
		"note":     primitive.Regex{Pattern: regexpQuote(order.OrderID)},
	}).Decode(&existingByOrder)
	if err == nil {
		txIDStr := existingByOrder.ID.Hex()
		order.TransactionID = &txIDStr
		_, _ = h.paymentOrdersCol().UpdateOne(ctx, bson.M{"_id": order.ID}, bson.M{"$set": bson.M{"transactionId": txIDStr}})
		return &existingByOrder, nil
	}

	weeksDesc := ""
	if len(order.AllocatedWeeks) == 1 {
		weeksDesc = order.AllocatedWeeks[0]
	} else if len(order.AllocatedWeeks) > 1 {
		weeksDesc = fmt.Sprintf("%s s/d %s", order.AllocatedWeeks[0], order.AllocatedWeeks[len(order.AllocatedWeeks)-1])
	}

	now := time.Now()
	period := order.Period
	mID := order.MemberID
	newTx := models.Transaction{
		ID:             primitive.NewObjectID(),
		Type:           "in",
		Title:          fmt.Sprintf("Kas OSIS (QRIS) - %s (%d Minggu)", order.MemberName, len(order.AllocatedWeeks)),
		Category:       "Kas Anggota",
		Amount:         order.Amount,
		Date:           getTodayDate(),
		Time:           getCurrentTime(),
		Recorder:       "System Gateway (QRIS)",
		IconBrand:      "kas",
		MemberID:       &mID,
		Period:         &period,
		AllocatedWeeks: order.AllocatedWeeks,
		WeeksCount:     len(order.AllocatedWeeks),
		WalletType:     "digital",
		Note:           fmt.Sprintf("Pembayaran otomatis via QRIS / DANA (Order: %s, Periode: %s)", order.OrderID, weeksDesc),
		IsVoid:         false,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if _, err := h.transactionsCol().InsertOne(ctx, newTx); err != nil {
		return nil, err
	}

	txIDStr := newTx.ID.Hex()
	order.TransactionID = &txIDStr
	_, _ = h.paymentOrdersCol().UpdateOne(ctx, bson.M{"_id": order.ID}, bson.M{"$set": bson.M{"transactionId": txIDStr}})

	return &newTx, nil
}

func regexpQuote(s string) string {
	replacer := strings.NewReplacer(".", "\\.", "-", "\\-", "+", "\\+", "*", "\\*", "?", "\\?", "(", "\\(", ")", "\\)", "[", "\\[", "]", "\\]")
	return replacer.Replace(s)
}
