package models

import "time"

type Draft struct {
	ID        string    `gorm:"primaryKey" json:"id"`
	Owner     string    `gorm:"index:idx_draft_owner" json:"-"`
	Kind      string    `gorm:"index:idx_draft_owner" json:"kind"`
	Title     string    `json:"title"`
	Payload   string    `json:"payload,omitempty"`
	Revision  int64     `json:"revision"`
	UpdatedAt time.Time `json:"updated_at"`
}
