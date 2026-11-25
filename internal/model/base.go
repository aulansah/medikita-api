// Package model berisi tipe dasar yang dipakai semua entitas: primary key UUID,
// timestamp, dan soft delete.
package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Base dipakai sebagai embedded struct di semua entitas.
// UUID dipilih sebagai primary key supaya id aman dibocorkan di URL (tidak bisa ditebak
// seperti id berurutan) dan supaya data dari beberapa sumber bisa digabung tanpa bentrok.
type Base struct {
	ID        uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	CreatedAt time.Time      `json:"createdAt"`
	UpdatedAt time.Time      `json:"updatedAt"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// BeforeCreate mengisi UUID di aplikasi kalau belum ada, supaya id sudah diketahui
// sebelum INSERT (berguna untuk log dan relasi) tanpa bergantung pada default DB.
func (b *Base) BeforeCreate(*gorm.DB) error {
	if b.ID == uuid.Nil {
		b.ID = uuid.New()
	}
	return nil
}
