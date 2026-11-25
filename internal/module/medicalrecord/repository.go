package medicalrecord

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/aulansah/medikita-api/internal/database"
)

var ErrNotFound = errors.New("rekam medis tidak ditemukan")

type Repository interface {
	Create(ctx context.Context, r *MedicalRecord) error
	FindByID(ctx context.Context, id uuid.UUID) (*MedicalRecord, error)
	FindByAppointment(ctx context.Context, appointmentID uuid.UUID) (*MedicalRecord, error)
	ExistsByAppointment(ctx context.Context, appointmentID uuid.UUID) (bool, error)
	CreatePrescription(ctx context.Context, p *Prescription) error
	FindPrescriptionByRecord(ctx context.Context, recordID uuid.UUID) (*Prescription, error)
}

type gormRepository struct{ db *gorm.DB }

func NewGormRepository(db *gorm.DB) Repository { return &gormRepository{db: db} }

func (r *gormRepository) conn(ctx context.Context) *gorm.DB { return database.Conn(ctx, r.db) }

func (r *gormRepository) Create(ctx context.Context, rec *MedicalRecord) error {
	return r.conn(ctx).Create(rec).Error
}

func (r *gormRepository) FindByID(ctx context.Context, id uuid.UUID) (*MedicalRecord, error) {
	return r.first(ctx, "medical_records.id = ?", id)
}

func (r *gormRepository) FindByAppointment(ctx context.Context, appointmentID uuid.UUID) (*MedicalRecord, error) {
	return r.first(ctx, "medical_records.appointment_id = ?", appointmentID)
}

func (r *gormRepository) first(ctx context.Context, query string, args ...any) (*MedicalRecord, error) {
	var rec MedicalRecord
	err := r.conn(ctx).
		Preload("Prescription").
		Preload("Prescription.Items").
		Preload("Prescription.Items.Medicine").
		Where(query, args...).First(&rec).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &rec, nil
}

func (r *gormRepository) ExistsByAppointment(ctx context.Context, appointmentID uuid.UUID) (bool, error) {
	var count int64
	err := r.conn(ctx).Model(&MedicalRecord{}).Where("appointment_id = ?", appointmentID).Count(&count).Error
	return count > 0, err
}

// CreatePrescription menyimpan resep beserta itemnya sekaligus (GORM menulis anak otomatis).
func (r *gormRepository) CreatePrescription(ctx context.Context, p *Prescription) error {
	return r.conn(ctx).Create(p).Error
}

func (r *gormRepository) FindPrescriptionByRecord(ctx context.Context, recordID uuid.UUID) (*Prescription, error) {
	var p Prescription
	err := r.conn(ctx).Preload("Items").Preload("Items.Medicine").
		Where("medical_record_id = ?", recordID).First(&p).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}
