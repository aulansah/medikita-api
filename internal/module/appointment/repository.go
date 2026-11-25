package appointment

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/aulansah/medikita-api/internal/database"
)

var ErrNotFound = errors.New("kunjungan tidak ditemukan")

type ListFilter struct {
	PatientID  *uuid.UUID
	DoctorID   *uuid.UUID
	ScheduleID *uuid.UUID
	Date       *time.Time
	Status     *Status
	Offset     int
	Limit      int
}

type Repository interface {
	Create(ctx context.Context, a *Appointment) error
	Update(ctx context.Context, a *Appointment) error
	FindByID(ctx context.Context, id uuid.UUID) (*Appointment, error)
	FindByCode(ctx context.Context, code string) (*Appointment, error)
	FindByIdempotencyKey(ctx context.Context, patientID uuid.UUID, key string) (*Appointment, error)
	List(ctx context.Context, f ListFilter) ([]Appointment, int64, error)
	CountActiveBySlot(ctx context.Context, scheduleID uuid.UUID, date time.Time) (int64, error)
	MaxQueueNo(ctx context.Context, scheduleID uuid.UUID, date time.Time) (int, error)
	ExistsActiveForPatientSlot(ctx context.Context, patientID, scheduleID uuid.UUID, date time.Time) (bool, error)
}

type gormRepository struct{ db *gorm.DB }

func NewGormRepository(db *gorm.DB) Repository { return &gormRepository{db: db} }

func (r *gormRepository) conn(ctx context.Context) *gorm.DB { return database.Conn(ctx, r.db) }

// withRelations memuat pasien, jadwal, dokter, dan poliklinik sekaligus supaya response
// lengkap tanpa query N+1 saat daftar antrian ditampilkan.
func (r *gormRepository) withRelations(ctx context.Context) *gorm.DB {
	return r.conn(ctx).
		Preload("Patient").
		Preload("Schedule").
		Preload("Schedule.Doctor").
		Preload("Schedule.Doctor.Polyclinic")
}

func (r *gormRepository) Create(ctx context.Context, a *Appointment) error {
	return r.conn(ctx).Create(a).Error
}

func (r *gormRepository) Update(ctx context.Context, a *Appointment) error {
	return r.conn(ctx).Model(a).Select("status", "updated_at").Updates(map[string]any{
		"status":     a.Status,
		"updated_at": time.Now().UTC(),
	}).Error
}

func (r *gormRepository) FindByID(ctx context.Context, id uuid.UUID) (*Appointment, error) {
	var a Appointment
	if err := r.withRelations(ctx).First(&a, "appointments.id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &a, nil
}

func (r *gormRepository) FindByCode(ctx context.Context, code string) (*Appointment, error) {
	var a Appointment
	if err := r.withRelations(ctx).First(&a, "appointments.code = ?", code).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &a, nil
}

func (r *gormRepository) FindByIdempotencyKey(ctx context.Context, patientID uuid.UUID, key string) (*Appointment, error) {
	var a Appointment
	err := r.withRelations(ctx).
		First(&a, "appointments.patient_id = ? AND appointments.idempotency_key = ?", patientID, key).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &a, nil
}

func (r *gormRepository) List(ctx context.Context, f ListFilter) ([]Appointment, int64, error) {
	q := r.conn(ctx).Model(&Appointment{}).
		Joins("JOIN doctor_schedules ON doctor_schedules.id = appointments.schedule_id")
	if f.PatientID != nil {
		q = q.Where("appointments.patient_id = ?", *f.PatientID)
	}
	if f.ScheduleID != nil {
		q = q.Where("appointments.schedule_id = ?", *f.ScheduleID)
	}
	if f.DoctorID != nil {
		q = q.Where("doctor_schedules.doctor_id = ?", *f.DoctorID)
	}
	if f.Date != nil {
		q = q.Where("appointments.appointment_date = ?", *f.Date)
	}
	if f.Status != nil {
		q = q.Where("appointments.status = ?", *f.Status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []Appointment
	err := q.Preload("Patient").
		Preload("Schedule").Preload("Schedule.Doctor").Preload("Schedule.Doctor.Polyclinic").
		Order("appointments.appointment_date desc, doctor_schedules.start_time asc, appointments.queue_no asc").
		Offset(f.Offset).Limit(f.Limit).Find(&items).Error
	return items, total, err
}

// CountActiveBySlot menghitung pemakaian kuota: semua status kecuali CANCELLED.
func (r *gormRepository) CountActiveBySlot(ctx context.Context, scheduleID uuid.UUID, date time.Time) (int64, error) {
	var count int64
	err := r.conn(ctx).Model(&Appointment{}).
		Where("schedule_id = ? AND appointment_date = ? AND status <> ?", scheduleID, date, StatusCancelled).
		Count(&count).Error
	return count, err
}

// MaxQueueNo sengaja ikut menghitung booking yang dibatalkan, supaya nomor antrian
// tidak pernah dipakai ulang dan tidak melanggar unique index.
func (r *gormRepository) MaxQueueNo(ctx context.Context, scheduleID uuid.UUID, date time.Time) (int, error) {
	var max *int
	err := r.conn(ctx).Model(&Appointment{}).
		Where("schedule_id = ? AND appointment_date = ?", scheduleID, date).
		Select("MAX(queue_no)").Scan(&max).Error
	if err != nil || max == nil {
		return 0, err
	}
	return *max, nil
}

func (r *gormRepository) ExistsActiveForPatientSlot(ctx context.Context, patientID, scheduleID uuid.UUID, date time.Time) (bool, error) {
	var count int64
	err := r.conn(ctx).Model(&Appointment{}).
		Where("patient_id = ? AND schedule_id = ? AND appointment_date = ? AND status <> ?",
			patientID, scheduleID, date, StatusCancelled).
		Count(&count).Error
	return count > 0, err
}
