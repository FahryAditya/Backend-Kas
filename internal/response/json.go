package response

import (
	"encoding/json"
	"net/http"

	"go.mongodb.org/mongo-driver/mongo"
)

type APIResponse struct {
	Success bool        `json:"success"`
	Message string      `json:"message,omitempty"`
	Data    interface{} `json:"data,omitempty"`
}

func JSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func Success(w http.ResponseWriter, status int, message string, data interface{}) {
	JSON(w, status, APIResponse{
		Success: true,
		Message: message,
		Data:    data,
	})
}

func Error(w http.ResponseWriter, status int, message string) {
	JSON(w, status, APIResponse{
		Success: false,
		Message: message,
	})
}

func HandleMongoError(w http.ResponseWriter, err error, fallbackMsg string) {
	if mongo.IsDuplicateKeyError(err) {
		Error(w, http.StatusBadRequest, "Duplikasi data: Entri sudah terdaftar sebelumnya.")
		return
	}
	Error(w, http.StatusInternalServerError, fallbackMsg+": "+err.Error())
}
