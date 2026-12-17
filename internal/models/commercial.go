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

type AuditChange struct {
	ID        int64   `gorm:"primaryKey" json:"id"`
	EntryID   int64   `gorm:"index" json:"entry_id"`
	Resource  string  `json:"resource"`
	Operation string  `json:"operation"`
	OldData   *string `gorm:"type:jsonb" json:"before"`
	NewData   *string `gorm:"type:jsonb" json:"after"`
}
