// Package medicalrecord menyimpan hasil pemeriksaan dokter dan e-resepnya.
package medicalrecord

import (
	"github.com/google/uuid"

	"github.com/aulansah/medikita-api/internal/model"
	"github.com/aulansah/medikita-api/internal/module/master"
)

type MedicalRecord struct {
	model.Base
	AppointmentID uuid.UUID     `gorm:"type:uuid;not null" json:"appointmentId"`
	Anamnesis     *string       `json:"anamnesis"`
	Diagnosis     string        `gorm:"size:255;not null" json:"diagnosis"`
	ICD10Code     *string       `gorm:"column:icd10_code;size:10" json:"icd10Code"`
	Notes         *string       `json:"notes"`
	Prescription  *Prescription `gorm:"foreignKey:MedicalRecordID" json:"prescription,omitempty"`
}

func (MedicalRecord) TableName() string { return "medical_records" }

type Prescription struct {
	model.Base
	MedicalRecordID uuid.UUID          `gorm:"type:uuid;not null" json:"-"`
	Notes           *string            `json:"notes"`
	Items           []PrescriptionItem `gorm:"foreignKey:PrescriptionID" json:"items"`
}

func (Prescription) TableName() string { return "prescriptions" }

type PrescriptionItem struct {
	model.Base
	PrescriptionID uuid.UUID        `gorm:"type:uuid;not null" json:"-"`
	MedicineID     uuid.UUID        `gorm:"type:uuid;not null" json:"-"`
	Dosage         string           `gorm:"size:100;not null" json:"dosage"`
	Quantity       int              `gorm:"not null" json:"quantity"`
	Instructions   *string          `gorm:"size:255" json:"instructions"`
	Medicine       *master.Medicine `gorm:"foreignKey:MedicineID" json:"medicine,omitempty"`
}

func (PrescriptionItem) TableName() string { return "prescription_items" }
