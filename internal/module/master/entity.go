// Package master mengelola data acuan rumah sakit: poliklinik, dokter, jadwal praktik, dan obat.
package master

import (
	"time"

	"github.com/google/uuid"

	"github.com/aulansah/medikita-api/internal/model"
)

type Polyclinic struct {
	model.Base
	Code        string `gorm:"size:20;not null" json:"code"`
	Name        string `gorm:"size:100;not null" json:"name"`
	Description string `json:"description,omitempty"`
}

func (Polyclinic) TableName() string { return "polyclinics" }

type Doctor struct {
	model.Base
	UserID         uuid.UUID   `gorm:"type:uuid;not null" json:"-"`
	PolyclinicID   uuid.UUID   `gorm:"type:uuid;not null" json:"-"`
	Name           string      `gorm:"size:100;not null" json:"name"`
	Specialization string      `gorm:"size:100;not null" json:"specialization"`
	STRNumber      *string     `gorm:"column:str_number;size:50" json:"strNumber"`
	IsActive       bool        `gorm:"not null;default:true" json:"isActive"`
	Polyclinic     *Polyclinic `gorm:"foreignKey:PolyclinicID" json:"polyclinic,omitempty"`
}

func (Doctor) TableName() string { return "doctors" }

type Schedule struct {
	model.Base
	DoctorID  uuid.UUID       `gorm:"type:uuid;not null" json:"doctorId"`
	DayOfWeek int             `gorm:"not null" json:"dayOfWeek"` // 1 = Senin ... 7 = Minggu
	StartTime model.ClockTime `gorm:"type:time;not null" json:"startTime"`
	EndTime   model.ClockTime `gorm:"type:time;not null" json:"endTime"`
	Quota     int             `gorm:"not null" json:"quota"`
	IsActive  bool            `gorm:"not null;default:true" json:"isActive"`
	Doctor    *Doctor         `gorm:"foreignKey:DoctorID" json:"doctor,omitempty"`
}

func (Schedule) TableName() string { return "doctor_schedules" }

// AppliesOn memberi tahu apakah jadwal ini berlaku pada tanggal tertentu.
// Go memakai Minggu = 0, sedangkan sistem ini memakai ISO (Senin = 1 ... Minggu = 7).
func (s Schedule) AppliesOn(date time.Time) bool {
	day := int(date.Weekday())
	if day == 0 {
		day = 7
	}
	return s.DayOfWeek == day
}

type Medicine struct {
	model.Base
	Code  string `gorm:"size:20;not null" json:"code"`
	Name  string `gorm:"size:150;not null" json:"name"`
	Unit  string `gorm:"size:30;not null" json:"unit"`
	Stock int    `gorm:"not null;default:0" json:"stock"`
}

func (Medicine) TableName() string { return "medicines" }

// DayName dipakai di pesan error dan dokumentasi supaya hari tampil dalam bahasa Indonesia.
func DayName(dayOfWeek int) string {
	names := []string{"Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu", "Minggu"}
	if dayOfWeek < 1 || dayOfWeek > 7 {
		return "Hari tidak valid"
	}
	return names[dayOfWeek-1]
}
