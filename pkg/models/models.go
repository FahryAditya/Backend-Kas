package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type FeeHistoryItem struct {
	Fee           float64 `bson:"fee" json:"fee"`
	EffectiveDate string  `bson:"effectiveDate" json:"effectiveDate"`
}

type HolidayItem struct {
	Date   string `bson:"date" json:"date"`
	Reason string `bson:"reason" json:"reason"`
}

type Setting struct {
	ID                  string           `bson:"_id" json:"_id"`
	OrgName             string           `bson:"orgName" json:"orgName"`
	SchoolName          string           `bson:"schoolName" json:"schoolName"`
	TreasurerName       string           `bson:"treasurerName" json:"treasurerName"`
	InitialBalance      float64          `bson:"initialBalance" json:"initialBalance"`
	KasFee              float64          `bson:"kasFee" json:"kasFee"`
	KasFeeEffectiveDate string           `bson:"kasFeeEffectiveDate" json:"kasFeeEffectiveDate"`
	FeeHistory          []FeeHistoryItem `bson:"feeHistory" json:"feeHistory"`
	Holidays            []HolidayItem    `bson:"holidays" json:"holidays"`
	ActivePeriod        string           `bson:"activePeriod" json:"activePeriod"`
	CurrencyStyle       string           `bson:"currencyStyle" json:"currencyStyle"`
	CategoriesIn        []string         `bson:"categoriesIn" json:"categoriesIn"`
	CategoriesOut       []string         `bson:"categoriesOut" json:"categoriesOut"`
	CreatedAt           time.Time        `bson:"createdAt,omitempty" json:"createdAt,omitempty"`
	UpdatedAt           time.Time        `bson:"updatedAt,omitempty" json:"updatedAt,omitempty"`
}

func DefaultSetting() Setting {
	now := time.Now()
	return Setting{
		ID:                  "main_config",
		OrgName:             "OSIS SKARLAKES",
		SchoolName:          "SMK Airlangga & SMK Kesehatan Airlangga",
		TreasurerName:       "Bendahara OSIS",
		InitialBalance:      0,
		KasFee:              2000,
		KasFeeEffectiveDate: "2026-10-01",
		FeeHistory:          []FeeHistoryItem{},
		Holidays:            []HolidayItem{},
		ActivePeriod:        "2026-10",
		CurrencyStyle:       "idr",
		CategoriesIn: []string{
			"Kas Anggota",
			"Dana Sekolah",
			"Sponsorship",
			"Donasi Alumni",
			"Bazar OSIS",
		},
		CategoriesOut: []string{
			"Perlengkapan OSIS",
			"Konsumsi Rapat",
			"Administrasi & Cetak",
			"Dokumentasi & Publikasi",
			"Transportasi",
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
}

type Member struct {
	ID        primitive.ObjectID `bson:"_id,omitempty" json:"_id"`
	Name      string             `bson:"name" json:"name"`
	Nickname  string             `bson:"nickname" json:"nickname"`
	Role      string             `bson:"role" json:"role"`
	ClassName string             `bson:"className" json:"className"`
	IsActive  bool               `bson:"isActive" json:"isActive"`
	CreatedAt time.Time          `bson:"createdAt" json:"createdAt"`
	UpdatedAt time.Time          `bson:"updatedAt" json:"updatedAt"`
}

type MemberWithStatus struct {
	Member
	IsPaid            bool                `json:"isPaid"`
	PaidAmount        float64             `json:"paidAmount"`
	PaidTransactionID *primitive.ObjectID `json:"paidTransactionId"`
	PaidDate          *string             `json:"paidDate"`
}

type Transaction struct {
	ID              primitive.ObjectID  `bson:"_id,omitempty" json:"_id"`
	Type            string              `bson:"type" json:"type"`
	Title           string              `bson:"title" json:"title"`
	Category        string              `bson:"category" json:"category"`
	Amount          float64             `bson:"amount" json:"amount"`
	Date            string              `bson:"date" json:"date"`
	Time            string              `bson:"time" json:"time"`
	Recorder        string              `bson:"recorder" json:"recorder"`
	IconBrand       string              `bson:"iconBrand" json:"iconBrand"`
	MemberID        *primitive.ObjectID `bson:"memberId,omitempty" json:"memberId"`
	Period          *string             `bson:"period,omitempty" json:"period"`
	AllocatedWeeks  []string            `bson:"allocatedWeeks" json:"allocatedWeeks"`
	WeeksCount      int                 `bson:"weeksCount" json:"weeksCount"`
	Note            string              `bson:"note" json:"note"`
	WalletType      string              `bson:"walletType" json:"walletType"`
	ReceiptImageURL *string             `bson:"receiptImageUrl,omitempty" json:"receiptImageUrl"`
	IsVoid          bool                `bson:"isVoid,omitempty" json:"isVoid,omitempty"`
	CreatedAt       time.Time           `bson:"createdAt" json:"createdAt"`
	UpdatedAt       time.Time           `bson:"updatedAt" json:"updatedAt"`
}

type TransactionPopulated struct {
	ID              primitive.ObjectID `bson:"_id,omitempty" json:"_id"`
	Type            string             `bson:"type" json:"type"`
	Title           string             `bson:"title" json:"title"`
	Category        string             `bson:"category" json:"category"`
	Amount          float64            `bson:"amount" json:"amount"`
	Date            string             `bson:"date" json:"date"`
	Time            string             `bson:"time" json:"time"`
	Recorder        string             `bson:"recorder" json:"recorder"`
	IconBrand       string             `bson:"iconBrand" json:"iconBrand"`
	MemberID        interface{}        `bson:"memberId,omitempty" json:"memberId"`
	Period          *string            `bson:"period,omitempty" json:"period"`
	AllocatedWeeks  []string           `bson:"allocatedWeeks" json:"allocatedWeeks"`
	WeeksCount      int                `bson:"weeksCount" json:"weeksCount"`
	Note            string             `bson:"note" json:"note"`
	WalletType      string             `bson:"walletType" json:"walletType"`
	ReceiptImageURL *string            `bson:"receiptImageUrl,omitempty" json:"receiptImageUrl"`
	CreatedAt       time.Time          `bson:"createdAt" json:"createdAt"`
	UpdatedAt       time.Time          `bson:"updatedAt" json:"updatedAt"`
}

type PaymentOrder struct {
	ID                     primitive.ObjectID `bson:"_id,omitempty" json:"_id"`
	OrderID                string             `bson:"orderId" json:"orderId"`
	MemberID               primitive.ObjectID `bson:"memberId" json:"memberId"`
	MemberName             string             `bson:"memberName" json:"memberName"`
	MemberRole             string             `bson:"memberRole" json:"memberRole"`
	AllocatedWeeks         []string           `bson:"allocatedWeeks" json:"allocatedWeeks"`
	Period                 string             `bson:"period" json:"period"`
	Amount                 float64            `bson:"amount" json:"amount"`
	AdminFee               float64            `bson:"adminFee" json:"adminFee"`
	TotalAmount            float64            `bson:"totalAmount" json:"totalAmount"`
	PaymentType            string             `bson:"paymentType" json:"paymentType"`
	QRCodeURL              *string            `bson:"qrCodeUrl" json:"qrCodeUrl"`
	QRString               *string            `bson:"qrString" json:"qrString"`
	DeeplinkURL            *string            `bson:"deeplinkUrl" json:"deeplinkUrl"`
	Status                 string             `bson:"status" json:"status"`
	TransactionID          *string            `bson:"transactionId" json:"transactionId"`
	PaymentGatewayResponse interface{}        `bson:"paymentGatewayResponse" json:"paymentGatewayResponse"`
	PaidAt                 *time.Time         `bson:"paidAt" json:"paidAt"`
	ExpiredAt              time.Time          `bson:"expiredAt" json:"expiredAt"`
	CreatedAt              time.Time          `bson:"createdAt" json:"createdAt"`
	UpdatedAt              time.Time          `bson:"updatedAt" json:"updatedAt"`
}

type AgendaParticipant struct {
	MemberID      string  `bson:"memberId" json:"memberId"`
	MemberName    string  `bson:"memberName" json:"memberName"`
	ClassName     string  `bson:"className" json:"className"`
	Grade         int     `bson:"grade" json:"grade"`
	IsPaid        bool    `bson:"isPaid" json:"isPaid"`
	PaidAmount    float64 `bson:"paidAmount" json:"paidAmount"`
	PaidAt        *string `bson:"paidAt" json:"paidAt"`
	TransactionID *string `bson:"transactionId" json:"transactionId"`
	WalletType    string  `bson:"walletType" json:"walletType"`
	Recorder      string  `bson:"recorder" json:"recorder"`
	Note          string  `bson:"note" json:"note"`
}

type Agenda struct {
	ID               primitive.ObjectID  `bson:"_id,omitempty" json:"_id"`
	Title            string              `bson:"title" json:"title"`
	Description      string              `bson:"description" json:"description"`
	FeeAmount        float64             `bson:"feeAmount" json:"feeAmount"`
	TargetAudience   string              `bson:"targetAudience" json:"targetAudience"`
	MergeWithMainKas bool                `bson:"mergeWithMainKas" json:"mergeWithMainKas"`
	CreatedAtDate    string              `bson:"createdAtDate" json:"createdAtDate"`
	DueDate          *string             `bson:"dueDate" json:"dueDate"`
	Participants     []AgendaParticipant `bson:"participants" json:"participants"`
	CreatedAt        time.Time           `bson:"createdAt" json:"createdAt"`
	UpdatedAt        time.Time           `bson:"updatedAt" json:"updatedAt"`
}
