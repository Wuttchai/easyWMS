package models

import (
	"github.com/google/uuid"
	"time"
)

type WarehouseOrder struct {
	ID         string     `gorm:"primaryKey" json:"id"`
	Kind       string     `json:"kind"`
	Reference  string     `gorm:"uniqueIndex" json:"reference"`
	Party      string     `json:"party"`
	ProductID  uuid.UUID  `json:"product_id" gorm:"index"`
	LocationID uuid.UUID  `json:"location_id"`
	Product    Product    `json:"product"`
	Location   Location   `json:"location"`
	Lot        string     `json:"lot"`
	Expiry     *time.Time `json:"expiry"`
	Qty        int64      `json:"qty"`
	Done       int64      `json:"done"`
	Status     string     `gorm:"index" json:"status"`
	Tracking   string     `json:"tracking"`
	CreatedBy  string     `json:"created_by"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

type StandardCost struct {
	ProductID uuid.UUID `gorm:"primaryKey" json:"product_id"`
	Product   Product   `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	Satang    int64     `json:"satang"`
}
