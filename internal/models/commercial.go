package models

import "time"

type Company struct {
	ID      int    `gorm:"primaryKey;autoIncrement:false" json:"-"`
	Name    string `json:"name"`
	Address string `json:"address"`
	Logo    string `json:"logo"`
	Prefix  string `json:"prefix"`
}
type DocumentCounter struct {
	Key  string `gorm:"primaryKey"`
	Last int64
}
type AuditEntry struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Actor     string    `json:"actor"`
	ActorID   string    `json:"actor_id"`
	Action    string    `json:"action"`
	Target    string    `json:"target"`
	Details   string    `json:"details"`
}
