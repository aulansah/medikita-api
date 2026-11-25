package master

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/aulansah/medikita-api/internal/database"
)

var (
	ErrPolyclinicNotFound = errors.New("poliklinik tidak ditemukan")
	ErrDoctorNotFound     = errors.New("dokter tidak ditemukan")
	ErrScheduleNotFound   = errors.New("jadwal tidak ditemukan")
)

type DoctorFilter struct {
	PolyclinicID *uuid.UUID
	ActiveOnly   bool
	Offset       int
	Limit        int
}

type Repository interface {
	ListPolyclinics(ctx context.Context) ([]Polyclinic, error)
	FindPolyclinicByID(ctx context.Context, id uuid.UUID) (*Polyclinic, error)

	ListDoctors(ctx context.Context, f DoctorFilter) ([]Doctor, int64, error)
	FindDoctorByID(ctx context.Context, id uuid.UUID) (*Doctor, error)
	FindDoctorByUserID(ctx context.Context, userID uuid.UUID) (*Doctor, error)
	CreateDoctor(ctx context.Context, d *Doctor) error
	UpdateDoctor(ctx context.Context, d *Doctor) error

	ListSchedules(ctx context.Context, doctorID uuid.UUID, activeOnly bool) ([]Schedule, error)
	ListSchedulesByDay(ctx context.Context, doctorID uuid.UUID, dayOfWeek int) ([]Schedule, error)
	FindScheduleByID(ctx context.Context, id uuid.UUID) (*Schedule, error)
	// LockSchedule membaca jadwal dengan SELECT ... FOR UPDATE; wajib dipanggil di dalam transaksi.
	LockSchedule(ctx context.Context, id uuid.UUID) (*Schedule, error)
	CreateSchedule(ctx context.Context, s *Schedule) error
	UpdateSchedule(ctx context.Context, s *Schedule) error
	HasOverlappingSchedule(ctx context.Context, doctorID uuid.UUID, dayOfWeek int, start, end string, excludeID *uuid.UUID) (bool, error)

	SearchMedicines(ctx context.Context, query string, offset, limit int) ([]Medicine, int64, error)
	FindMedicinesByIDs(ctx context.Context, ids []uuid.UUID) ([]Medicine, error)
}

type gormRepository struct{ db *gorm.DB }

func NewGormRepository(db *gorm.DB) Repository { return &gormRepository{db: db} }

func (r *gormRepository) conn(ctx context.Context) *gorm.DB { return database.Conn(ctx, r.db) }

func (r *gormRepository) ListPolyclinics(ctx context.Context) ([]Polyclinic, error) {
	var items []Polyclinic
	err := r.conn(ctx).Order("name asc").Find(&items).Error
	return items, err
}

func (r *gormRepository) FindPolyclinicByID(ctx context.Context, id uuid.UUID) (*Polyclinic, error) {
	var p Polyclinic
	if err := r.conn(ctx).First(&p, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPolyclinicNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *gormRepository) ListDoctors(ctx context.Context, f DoctorFilter) ([]Doctor, int64, error) {
	q := r.conn(ctx).Model(&Doctor{})
	if f.PolyclinicID != nil {
		q = q.Where("polyclinic_id = ?", *f.PolyclinicID)
	}
	if f.ActiveOnly {
		q = q.Where("is_active = true")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []Doctor
	err := q.Preload("Polyclinic").Order("name asc").Offset(f.Offset).Limit(f.Limit).Find(&items).Error
	return items, total, err
}

func (r *gormRepository) FindDoctorByID(ctx context.Context, id uuid.UUID) (*Doctor, error) {
	return r.firstDoctor(ctx, "doctors.id = ?", id)
}

func (r *gormRepository) FindDoctorByUserID(ctx context.Context, userID uuid.UUID) (*Doctor, error) {
	return r.firstDoctor(ctx, "doctors.user_id = ?", userID)
}

func (r *gormRepository) firstDoctor(ctx context.Context, query string, args ...any) (*Doctor, error) {
	var d Doctor
	if err := r.conn(ctx).Preload("Polyclinic").Where(query, args...).First(&d).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrDoctorNotFound
		}
		return nil, err
	}
	return &d, nil
}

func (r *gormRepository) CreateDoctor(ctx context.Context, d *Doctor) error {
	return r.conn(ctx).Create(d).Error
}

func (r *gormRepository) UpdateDoctor(ctx context.Context, d *Doctor) error {
	return r.conn(ctx).Save(d).Error
}

func (r *gormRepository) ListSchedules(ctx context.Context, doctorID uuid.UUID, activeOnly bool) ([]Schedule, error) {
	q := r.conn(ctx).Where("doctor_id = ?", doctorID)
	if activeOnly {
		q = q.Where("is_active = true")
	}
	var items []Schedule
	err := q.Order("day_of_week asc, start_time asc").Find(&items).Error
	return items, err
}

func (r *gormRepository) ListSchedulesByDay(ctx context.Context, doctorID uuid.UUID, dayOfWeek int) ([]Schedule, error) {
	var items []Schedule
	err := r.conn(ctx).
		Where("doctor_id = ? AND day_of_week = ? AND is_active = true", doctorID, dayOfWeek).
		Order("start_time asc").Find(&items).Error
	return items, err
}

func (r *gormRepository) FindScheduleByID(ctx context.Context, id uuid.UUID) (*Schedule, error) {
	var s Schedule
	err := r.conn(ctx).Preload("Doctor").Preload("Doctor.Polyclinic").First(&s, "doctor_schedules.id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrScheduleNotFound
		}
		return nil, err
	}
	return &s, nil
}

// LockSchedule mengunci baris jadwal sampai transaksi selesai. Ini yang membuat dua pasien
// yang booking bersamaan tidak bisa mendapat nomor antrian yang sama.
func (r *gormRepository) LockSchedule(ctx context.Context, id uuid.UUID) (*Schedule, error) {
	var s Schedule
	err := r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&s, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrScheduleNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *gormRepository) CreateSchedule(ctx context.Context, s *Schedule) error {
	return r.conn(ctx).Create(s).Error
}

func (r *gormRepository) UpdateSchedule(ctx context.Context, s *Schedule) error {
	return r.conn(ctx).Save(s).Error
}

// HasOverlappingSchedule mencegah satu dokter punya dua jadwal yang jamnya bertabrakan di hari sama.
func (r *gormRepository) HasOverlappingSchedule(ctx context.Context, doctorID uuid.UUID, dayOfWeek int, start, end string, excludeID *uuid.UUID) (bool, error) {
	q := r.conn(ctx).Model(&Schedule{}).
		Where("doctor_id = ? AND day_of_week = ? AND is_active = true", doctorID, dayOfWeek).
		Where("start_time < ?::time AND end_time > ?::time", end, start)
	if excludeID != nil {
		q = q.Where("id <> ?", *excludeID)
	}
	var count int64
	err := q.Count(&count).Error
	return count > 0, err
}

func (r *gormRepository) SearchMedicines(ctx context.Context, query string, offset, limit int) ([]Medicine, int64, error) {
	q := r.conn(ctx).Model(&Medicine{})
	if query != "" {
		q = q.Where("lower(name) LIKE ? OR lower(code) LIKE ?", "%"+query+"%", "%"+query+"%")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []Medicine
	err := q.Order("name asc").Offset(offset).Limit(limit).Find(&items).Error
	return items, total, err
}

func (r *gormRepository) FindMedicinesByIDs(ctx context.Context, ids []uuid.UUID) ([]Medicine, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var items []Medicine
	err := r.conn(ctx).Where("id IN ?", ids).Find(&items).Error
	return items, err
}
