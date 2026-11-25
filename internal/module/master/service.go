package master

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/aulansah/medikita-api/internal/database"
	"github.com/aulansah/medikita-api/internal/httpx"
	"github.com/aulansah/medikita-api/internal/model"
	"github.com/aulansah/medikita-api/internal/module/user"
	"github.com/aulansah/medikita-api/internal/security"
)

// BookingCounter disediakan modul appointment. Modul master hanya perlu tahu
// "berapa booking aktif di slot ini", bukan seluruh aturan appointment.
type BookingCounter interface {
	CountActiveBySlot(ctx context.Context, scheduleID uuid.UUID, date time.Time) (int64, error)
}

const cachePrefix = "master:"

type Service struct {
	repo     Repository
	users    user.Repository
	bookings BookingCounter
	cache    database.Cache
	tx       database.TxManager
	hasher   security.Hasher
	ttl      time.Duration
	log      *zap.Logger
	now      func() time.Time
}

func NewService(repo Repository, users user.Repository, bookings BookingCounter, cache database.Cache,
	tx database.TxManager, hasher security.Hasher, ttl time.Duration, log *zap.Logger) *Service {
	return &Service{repo: repo, users: users, bookings: bookings, cache: cache, tx: tx,
		hasher: hasher, ttl: ttl, log: log, now: time.Now}
}

// WithClock dipakai test supaya "hari ini" bisa dikunci.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

// ListPolyclinics di-cache: isinya jarang berubah tapi dibuka di layar pertama semua app.
func (s *Service) ListPolyclinics(ctx context.Context) ([]PolyclinicResponse, error) {
	key := cachePrefix + "polyclinics"
	var cached []PolyclinicResponse
	if hit, err := s.cache.GetJSON(ctx, key, &cached); err == nil && hit {
		return cached, nil
	} else if err != nil {
		s.log.Warn("cache poliklinik gagal dibaca", zap.Error(err))
	}

	items, err := s.repo.ListPolyclinics(ctx)
	if err != nil {
		return nil, err
	}
	res := make([]PolyclinicResponse, 0, len(items))
	for _, p := range items {
		res = append(res, NewPolyclinicResponse(p))
	}
	if err := s.cache.SetJSON(ctx, key, res, s.ttl); err != nil {
		s.log.Warn("cache poliklinik gagal ditulis", zap.Error(err))
	}
	return res, nil
}

func (s *Service) ListDoctors(ctx context.Context, polyclinicID *uuid.UUID, page httpx.Page, activeOnly bool) ([]DoctorResponse, int64, error) {
	items, total, err := s.repo.ListDoctors(ctx, DoctorFilter{
		PolyclinicID: polyclinicID, ActiveOnly: activeOnly,
		Offset: page.Offset(), Limit: page.Size,
	})
	if err != nil {
		return nil, 0, err
	}
	res := make([]DoctorResponse, 0, len(items))
	for _, d := range items {
		res = append(res, NewDoctorResponse(d))
	}
	return res, total, nil
}

func (s *Service) GetDoctor(ctx context.Context, id uuid.UUID) (*DoctorResponse, error) {
	d, err := s.repo.FindDoctorByID(ctx, id)
	if err != nil {
		return nil, translate(err)
	}
	res := NewDoctorResponse(*d)
	return &res, nil
}

// ListAvailability mengembalikan jadwal dokter pada satu tanggal beserta sisa kuotanya.
// Tidak di-cache karena nilainya berubah setiap ada booking baru.
func (s *Service) ListAvailability(ctx context.Context, doctorID uuid.UUID, dateStr string) ([]AvailabilityResponse, error) {
	date, err := parseDateNotPast(dateStr, s.now())
	if err != nil {
		return nil, err
	}
	if _, err := s.repo.FindDoctorByID(ctx, doctorID); err != nil {
		return nil, translate(err)
	}
	day := int(date.Weekday())
	if day == 0 {
		day = 7
	}
	schedules, err := s.repo.ListSchedulesByDay(ctx, doctorID, day)
	if err != nil {
		return nil, err
	}
	res := make([]AvailabilityResponse, 0, len(schedules))
	for _, sc := range schedules {
		booked, err := s.bookings.CountActiveBySlot(ctx, sc.ID, date)
		if err != nil {
			return nil, err
		}
		remaining := sc.Quota - int(booked)
		if remaining < 0 {
			remaining = 0
		}
		res = append(res, AvailabilityResponse{
			ScheduleResponse: NewScheduleResponse(sc),
			Date:             model.FormatDate(date),
			Booked:           int(booked),
			RemainingQuota:   remaining,
		})
	}
	return res, nil
}

func (s *Service) ListSchedules(ctx context.Context, doctorID uuid.UUID, activeOnly bool) ([]ScheduleResponse, error) {
	items, err := s.repo.ListSchedules(ctx, doctorID, activeOnly)
	if err != nil {
		return nil, err
	}
	res := make([]ScheduleResponse, 0, len(items))
	for _, sc := range items {
		res = append(res, NewScheduleResponse(sc))
	}
	return res, nil
}

func (s *Service) SearchMedicines(ctx context.Context, query string, page httpx.Page) ([]MedicineResponse, int64, error) {
	items, total, err := s.repo.SearchMedicines(ctx, strings.ToLower(strings.TrimSpace(query)), page.Offset(), page.Size)
	if err != nil {
		return nil, 0, err
	}
	res := make([]MedicineResponse, 0, len(items))
	for _, m := range items {
		res = append(res, NewMedicineResponse(m))
	}
	return res, total, nil
}

// CreateDoctor membuat akun login dan profil dokter dalam satu transaksi:
// kalau profil gagal dibuat, akun tidak boleh tertinggal.
func (s *Service) CreateDoctor(ctx context.Context, req CreateDoctorRequest) (*DoctorResponse, error) {
	var created *Doctor
	err := s.tx.Do(ctx, func(ctx context.Context) error {
		exists, err := s.users.ExistsByEmail(ctx, req.Email)
		if err != nil {
			return err
		}
		if exists {
			return httpx.New(httpx.CodeConflict, "Email sudah terdaftar")
		}
		if _, err := s.repo.FindPolyclinicByID(ctx, req.PolyclinicID); err != nil {
			return translate(err)
		}
		hash, err := s.hasher.Hash(req.Password)
		if err != nil {
			return err
		}
		u := user.New(strings.TrimSpace(req.Email), hash, security.RoleDoctor)
		if err := s.users.Create(ctx, u); err != nil {
			return err
		}
		doctor := &Doctor{
			UserID:         u.ID,
			PolyclinicID:   req.PolyclinicID,
			Name:           strings.TrimSpace(req.Name),
			Specialization: strings.TrimSpace(req.Specialization),
			IsActive:       true,
		}
		if str := strings.TrimSpace(req.STRNumber); str != "" {
			doctor.STRNumber = &str
		}
		if err := s.repo.CreateDoctor(ctx, doctor); err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return httpx.New(httpx.CodeConflict, "Nomor STR sudah terdaftar")
			}
			return err
		}
		full, err := s.repo.FindDoctorByID(ctx, doctor.ID)
		if err != nil {
			return err
		}
		created = full
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	res := NewDoctorResponse(*created)
	return &res, nil
}

func (s *Service) UpdateDoctor(ctx context.Context, id uuid.UUID, req UpdateDoctorRequest) (*DoctorResponse, error) {
	d, err := s.repo.FindDoctorByID(ctx, id)
	if err != nil {
		return nil, translate(err)
	}
	if _, err := s.repo.FindPolyclinicByID(ctx, req.PolyclinicID); err != nil {
		return nil, translate(err)
	}
	d.Name = strings.TrimSpace(req.Name)
	d.Specialization = strings.TrimSpace(req.Specialization)
	d.PolyclinicID = req.PolyclinicID
	if str := strings.TrimSpace(req.STRNumber); str != "" {
		d.STRNumber = &str
	} else {
		d.STRNumber = nil
	}
	if req.IsActive != nil {
		d.IsActive = *req.IsActive
	}
	d.Polyclinic = nil // biar GORM tidak ikut menyimpan relasi lama
	if err := s.repo.UpdateDoctor(ctx, d); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	full, err := s.repo.FindDoctorByID(ctx, id)
	if err != nil {
		return nil, err
	}
	res := NewDoctorResponse(*full)
	return &res, nil
}

// DeactivateDoctor tidak menghapus data: rekam medis dan riwayat booking harus tetap utuh.
func (s *Service) DeactivateDoctor(ctx context.Context, id uuid.UUID) error {
	d, err := s.repo.FindDoctorByID(ctx, id)
	if err != nil {
		return translate(err)
	}
	d.IsActive = false
	d.Polyclinic = nil
	if err := s.repo.UpdateDoctor(ctx, d); err != nil {
		return err
	}
	s.invalidate(ctx)
	return nil
}

func (s *Service) CreateSchedule(ctx context.Context, req ScheduleRequest) (*ScheduleResponse, error) {
	start, end, err := parseRange(req.StartTime, req.EndTime)
	if err != nil {
		return nil, err
	}
	if _, err := s.repo.FindDoctorByID(ctx, req.DoctorID); err != nil {
		return nil, translate(err)
	}
	overlap, err := s.repo.HasOverlappingSchedule(ctx, req.DoctorID, req.DayOfWeek, start.String(), end.String(), nil)
	if err != nil {
		return nil, err
	}
	if overlap {
		return nil, httpx.New(httpx.CodeConflict,
			fmt.Sprintf("Dokter ini sudah punya jadwal yang bertabrakan di hari %s", DayName(req.DayOfWeek)))
	}
	sc := &Schedule{
		DoctorID: req.DoctorID, DayOfWeek: req.DayOfWeek,
		StartTime: start, EndTime: end, Quota: req.Quota, IsActive: true,
	}
	if req.IsActive != nil {
		sc.IsActive = *req.IsActive
	}
	if err := s.repo.CreateSchedule(ctx, sc); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	res := NewScheduleResponse(*sc)
	return &res, nil
}

func (s *Service) UpdateSchedule(ctx context.Context, id uuid.UUID, req ScheduleRequest) (*ScheduleResponse, error) {
	sc, err := s.repo.FindScheduleByID(ctx, id)
	if err != nil {
		return nil, translate(err)
	}
	start, end, err := parseRange(req.StartTime, req.EndTime)
	if err != nil {
		return nil, err
	}
	overlap, err := s.repo.HasOverlappingSchedule(ctx, sc.DoctorID, req.DayOfWeek, start.String(), end.String(), &id)
	if err != nil {
		return nil, err
	}
	if overlap {
		return nil, httpx.New(httpx.CodeConflict,
			fmt.Sprintf("Jadwal bertabrakan dengan jadwal lain di hari %s", DayName(req.DayOfWeek)))
	}
	sc.DayOfWeek = req.DayOfWeek
	sc.StartTime = start
	sc.EndTime = end
	sc.Quota = req.Quota
	if req.IsActive != nil {
		sc.IsActive = *req.IsActive
	}
	sc.Doctor = nil
	if err := s.repo.UpdateSchedule(ctx, sc); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	res := NewScheduleResponse(*sc)
	return &res, nil
}

func (s *Service) DeactivateSchedule(ctx context.Context, id uuid.UUID) error {
	sc, err := s.repo.FindScheduleByID(ctx, id)
	if err != nil {
		return translate(err)
	}
	sc.IsActive = false
	sc.Doctor = nil
	if err := s.repo.UpdateSchedule(ctx, sc); err != nil {
		return err
	}
	s.invalidate(ctx)
	return nil
}

// invalidate menghapus seluruh cache master setelah data berubah.
// Lebih aman daripada menebak key mana saja yang terpengaruh.
func (s *Service) invalidate(ctx context.Context) {
	if err := s.cache.DeleteByPrefix(ctx, cachePrefix); err != nil {
		s.log.Warn("gagal menghapus cache master", zap.Error(err))
	}
}

func parseRange(startStr, endStr string) (model.ClockTime, model.ClockTime, error) {
	start, err := model.ParseClock(startStr)
	if err != nil {
		return model.ClockTime{}, model.ClockTime{}, httpx.Validation(err.Error())
	}
	end, err := model.ParseClock(endStr)
	if err != nil {
		return model.ClockTime{}, model.ClockTime{}, httpx.Validation(err.Error())
	}
	if !start.Before(end) {
		return model.ClockTime{}, model.ClockTime{}, httpx.Validation("Jam selesai harus setelah jam mulai")
	}
	return start, end, nil
}

func parseDateNotPast(dateStr string, now time.Time) (time.Time, error) {
	if strings.TrimSpace(dateStr) == "" {
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC), nil
	}
	date, err := model.ParseDate(dateStr)
	if err != nil {
		return time.Time{}, httpx.Validation(err.Error())
	}
	return date, nil
}

// translate mengubah error repository jadi error HTTP yang rapi.
func translate(err error) error {
	switch {
	case errors.Is(err, ErrDoctorNotFound):
		return httpx.NotFound("Dokter")
	case errors.Is(err, ErrPolyclinicNotFound):
		return httpx.NotFound("Poliklinik")
	case errors.Is(err, ErrScheduleNotFound):
		return httpx.NotFound("Jadwal")
	default:
		return err
	}
}
