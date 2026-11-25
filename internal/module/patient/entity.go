// Package patient menyimpan profil pasien yang menempel pada satu akun user.
package patient

import (
	"time"

	"github.com/google/uuid"

	"github.com/aulansah/medikita-api/internal/model"
)

type Gender string

const (
	GenderMale   Gender = "MALE"
	GenderFemale Gender = "FEMALE"
)

type Patient struct {
	model.Base
	UserID    uuid.UUID `gorm:"type:uuid;not null" json:"userId"`
	NIK       string    `gorm:"size:16;not null" json:"nik"`
	Name      string    `gorm:"size:100;not null" json:"name"`
	BirthDate time.Time `gorm:"type:date;not null" json:"-"`
	Gender    Gender    `gorm:"size:10;not null" json:"gender"`
	Phone     string    `gorm:"size:20;not null" json:"phone"`
	Address   string    `json:"address,omitempty"`
}

func (Patient) TableName() string { return "patients" }

func (p Patient) BirthDateString() string { return model.FormatDate(p.BirthDate) }

// Age menghitung umur pada tanggal tertentu; dipakai dokter saat membaca rekam medis.
func (p Patient) Age(at time.Time) int {
	years := at.Year() - p.BirthDate.Year()
	if at.YearDay() < p.BirthDate.YearDay() {
		years--
	}
	if years < 0 {
		return 0
	}
	return years
}
