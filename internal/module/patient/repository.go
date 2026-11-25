package patient

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/aulansah/medikita-api/internal/database"
)

var ErrNotFound = errors.New("profil pasien tidak ditemukan")

type Repository interface {
	Create(ctx context.Context, p *Patient) error
	Update(ctx context.Context, p *Patient) error
	FindByID(ctx context.Context, id uuid.UUID) (*Patient, error)
	FindByUserID(ctx context.Context, userID uuid.UUID) (*Patient, error)
	ExistsByNIK(ctx context.Context, nik string) (bool, error)
}

type gormRepository struct{ db *gorm.DB }

func NewGormRepository(db *gorm.DB) Repository { return &gormRepository{db: db} }

func (r *gormRepository) conn(ctx context.Context) *gorm.DB { return database.Conn(ctx, r.db) }

func (r *gormRepository) Create(ctx context.Context, p *Patient) error {
	return r.conn(ctx).Create(p).Error
}

func (r *gormRepository) Update(ctx context.Context, p *Patient) error {
	return r.conn(ctx).Save(p).Error
}

func (r *gormRepository) FindByID(ctx context.Context, id uuid.UUID) (*Patient, error) {
	return r.first(ctx, "id = ?", id)
}

func (r *gormRepository) FindByUserID(ctx context.Context, userID uuid.UUID) (*Patient, error) {
	return r.first(ctx, "user_id = ?", userID)
}

func (r *gormRepository) first(ctx context.Context, query string, args ...any) (*Patient, error) {
	var p Patient
	if err := r.conn(ctx).Where(query, args...).First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *gormRepository) ExistsByNIK(ctx context.Context, nik string) (bool, error) {
	var count int64
	err := r.conn(ctx).Model(&Patient{}).Where("nik = ?", nik).Count(&count).Error
	return count > 0, err
}
