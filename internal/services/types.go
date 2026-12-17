package services

import "time"

type ReceiveRequest struct {
	Items        []ReceiveItem `json:"items" binding:"omitempty,dive"`
	SupplierCode string        `json:"supplier_code"`
	Reference    string        `json:"reference"`
	ReasonCode   string        `json:"reason_code"`
	Note         string        `json:"note"`
	CreatedBy    string        `json:"-"`
}

type ReceiveItem struct {
	Unit         string     `json:"unit"`
	UnitFactor   float64    `json:"unit_factor"`
	SKU          string     `json:"sku" binding:"required"`
	LocationCode string     `json:"location_code" binding:"required"`
	Qty          float64    `json:"qty" binding:"required,gt=0"`
	LotNo        string     `json:"lot_no"`
	MfgDate      *time.Time `json:"mfg_date"`
	ExpDate      *time.Time `json:"exp_date"`
}

type MovementRequest struct {
	documentID   string
	receiveUnit  string
	unitFactor   float64
	receiptID    string
	receiptLine  int
	SupplierCode string     `json:"supplier_code"`
	IssuePurpose string     `json:"issue_purpose"`
	CustomerCode string     `json:"customer_code"`
	SKU          string     `json:"sku" binding:"required"`
	LocationCode string     `json:"location_code" binding:"required"`
	Qty          float64    `json:"qty" binding:"required,gt=0"`
	LotNo        string     `json:"lot_no"`
	MfgDate      *time.Time `json:"mfg_date"`
	ExpDate      *time.Time `json:"exp_date"`
	Reference    string     `json:"reference"`
	ReasonCode   string     `json:"reason_code"`
	Note         string     `json:"note"`
	CreatedBy    string     `json:"-"`
}

type TransferRequest struct {
	LotNo        string `json:"lot_no"`
	documentID   string
	SKU          string  `json:"sku" binding:"required"`
	FromLocation string  `json:"from_location" binding:"required"`
	ToLocation   string  `json:"to_location" binding:"required"`
	Qty          float64 `json:"qty" binding:"required,gt=0"`
	Reference    string  `json:"reference"`
	ReasonCode   string  `json:"reason_code"`
	Note         string  `json:"note"`
	CreatedBy    string  `json:"-"`
}

type TransferDocumentRequest struct {
	Items      []TransferItem `json:"items" binding:"omitempty,dive"`
	Reference  string         `json:"reference"`
	ReasonCode string         `json:"reason_code"`
	Note       string         `json:"note"`
	CreatedBy  string         `json:"-"`
}

type TransferItem struct {
	LotNo        string  `json:"lot_no"`
	SKU          string  `json:"sku" binding:"required"`
	FromLocation string  `json:"from_location" binding:"required"`
	ToLocation   string  `json:"to_location" binding:"required"`
	Qty          float64 `json:"qty" binding:"required,gt=0"`
}

type CountItem struct {
	SKU          string   `json:"sku" binding:"required"`
	LocationCode string   `json:"location_code" binding:"required"`
	LotNo        string   `json:"lot_no"`
	CountedQty   *float64 `json:"counted_qty" binding:"required,gte=0"`
	SystemQty    *float64 `json:"system_qty" binding:"omitempty,gte=0"`
}

type CountDocument struct {
	Reference  string      `json:"reference"`
	ReasonCode string      `json:"reason_code"`
	Items      []CountItem `json:"items" binding:"omitempty,dive"`
	CreatedBy  string      `json:"-"`
}

type StockCountRequest struct {
	LotNo        string  `json:"lot_no"`
	SKU          string  `json:"sku" binding:"required"`
	LocationCode string  `json:"location_code" binding:"required"`
	CountedQty   float64 `json:"counted_qty" binding:"gte=0"`
	Reference    string  `json:"reference"`
	ReasonCode   string  `json:"reason_code"`
	CreatedBy    string  `json:"-"`
}

type AdjustmentRequest struct {
	LotNo        string  `json:"lot_no"`
	SKU          string  `json:"sku" binding:"required"`
	LocationCode string  `json:"location_code" binding:"required"`
	Qty          float64 `json:"qty" binding:"required,gt=0"`
	Direction    string  `json:"direction" binding:"required"`
	Reference    string  `json:"reference"`
	ReasonCode   string  `json:"reason_code"`
	Note         string  `json:"note"`
	RequestedBy  string  `json:"-"`
}
