package appointment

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
	"github.com/aulansah/medikita-api/internal/module/master"
	"github.com/aulansah/medikita-api/internal/module/patient"
	"github.com/aulansah/medikita-api/internal/security"
)

// MedicalRecordChecker disediakan modul medicalrecord. Appointment hanya perlu tahu
// apakah rekam medis sudah ditulis sebelum kunjungan boleh diselesaikan.
type MedicalRecordChecker interface {
	ExistsByAppointment(ctx context.Context, appointmentID uuid.UUID) (bool, error)
}

type Service struct {
	repo     Repository
	master   master.Repository
	patients patient.Repository
	records  MedicalRecordChecker
	tx       database.TxManager
	log      *zap.Logger
	now      func() time.Time
}

func NewService(repo Repository, masterRepo master.Repository, patients patient.Repository,
	records MedicalRecordChecker, tx database.TxManager, log *zap.Logger) *Service {
	return &Service{repo: repo, master: masterRepo, patients: patients, records: records,
		tx: tx, log: log, now: time.Now}
}

func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

func (s *Service) today() time.Time {
	n := s.now()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// Book membuat booking baru. Seluruh pemeriksaan kuota dan penomoran antrian berjalan
// di dalam satu transaksi dengan baris jadwal terkunci (SELECT ... FOR UPDATE),
// supaya dua pasien yang menekan tombol bersamaan tidak mendapat nomor yang sama.
func (s *Service) Book(ctx context.Context, userID uuid.UUID, req CreateRequest) (*Response, error) {
	date, err := model.ParseDate(req.Date)
	if err != nil {
		return nil, httpx.Validation(err.Error())
	}
	p, err := s.patients.FindByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, patient.ErrNotFound) {
			return nil, httpx.NotFound("Profil pasien")
		}
		return nil, err
	}

	key := strings.TrimSpace(req.IdempotencyKey)
	if key != "" {
		// Klien mobile sering mengulang request saat sinyal jelek: kembalikan booking yang sama.
		if existing, err := s.repo.FindByIdempotencyKey(ctx, p.ID, key); err == nil {
			res := NewResponse(*existing)
			return &res, nil
		} else if !errors.Is(err, ErrNotFound) {
			return nil, err
		}
	}

	var created *Appointment
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		schedule, err := s.master.LockSchedule(ctx, req.ScheduleID)
		if err != nil {
			if errors.Is(err, master.ErrScheduleNotFound) {
				return httpx.NotFound("Jadwal")
			}
			return err
		}
		doctor, err := s.master.FindDoctorByID(ctx, schedule.DoctorID)
		if err != nil {
			return err
		}
		if !schedule.IsActive || !doctor.IsActive {
			return httpx.New(httpx.CodeConflict, "Jadwal ini sedang tidak dibuka")
		}
		if date.Before(s.today()) {
			return httpx.New(httpx.CodeDateInPast, "Tanggal kunjungan sudah lewat")
		}
		if !schedule.AppliesOn(date) {
			return httpx.New(httpx.CodeScheduleMismatch,
				fmt.Sprintf("Dokter tidak praktik di jadwal ini pada hari %s", master.DayName(isoWeekday(date))))
		}
		duplicate, err := s.repo.ExistsActiveForPatientSlot(ctx, p.ID, schedule.ID, date)
		if err != nil {
			return err
		}
		if duplicate {
			return httpx.New(httpx.CodeDuplicateBooking, "Kamu sudah punya booking di jadwal dan tanggal ini")
		}
		active, err := s.repo.CountActiveBySlot(ctx, schedule.ID, date)
		if err != nil {
			return err
		}
		if int(active) >= schedule.Quota {
			return httpx.New(httpx.CodeQuotaFull, "Kuota jadwal ini sudah penuh")
		}
		maxQueue, err := s.repo.MaxQueueNo(ctx, schedule.ID, date)
		if err != nil {
			return err
		}
		appt := &Appointment{
			Code:            BuildCode(date, schedule.ID, maxQueue+1),
			PatientID:       p.ID,
			ScheduleID:      schedule.ID,
			AppointmentDate: date,
			QueueNo:         maxQueue + 1,
			Status:          StatusBooked,
		}
		if c := strings.TrimSpace(req.Complaint); c != "" {
			appt.Complaint = &c
		}
		if key != "" {
			appt.IdempotencyKey = &key
		}
		if err := s.repo.Create(ctx, appt); err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return httpx.New(httpx.CodeDuplicateBooking, "Booking sudah pernah dibuat")
			}
			return err
		}
		full, err := s.repo.FindByID(ctx, appt.ID)
		if err != nil {
			return err
		}
		created = full
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("booking dibuat", zap.String("code", created.Code), zap.Int("queueNo", created.QueueNo))
	res := NewResponse(*created)
	return &res, nil
}

// Get mengembalikan detail kunjungan dengan pemeriksaan akses sesuai role.
func (s *Service) Get(ctx context.Context, actor security.Claims, id uuid.UUID) (*Response, error) {
	a, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, translate(err)
	}
	if err := s.authorize(ctx, actor, a); err != nil {
		return nil, err
	}
	res := NewResponse(*a)
	return &res, nil
}

// authorize: pasien hanya boleh melihat miliknya, dokter hanya pasiennya, admin semua.
func (s *Service) authorize(ctx context.Context, actor security.Claims, a *Appointment) error {
	switch actor.Role {
	case security.RoleAdmin:
		return nil
	case security.RolePatient:
		p, err := s.patients.FindByUserID(ctx, actor.UserID)
		if err != nil {
			return httpx.Forbidden()
		}
		if a.PatientID != p.ID {
			return httpx.Forbidden()
		}
		return nil
	case security.RoleDoctor:
		d, err := s.master.FindDoctorByUserID(ctx, actor.UserID)
		if err != nil {
			return httpx.Forbidden()
		}
		if a.Schedule == nil || a.Schedule.DoctorID != d.ID {
			return httpx.Forbidden()
		}
		return nil
	default:
		return httpx.Forbidden()
	}
}

func (s *Service) ListMine(ctx context.Context, userID uuid.UUID, status *Status, page httpx.Page) ([]Response, int64, error) {
	p, err := s.patients.FindByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, patient.ErrNotFound) {
			return nil, 0, httpx.NotFound("Profil pasien")
		}
		return nil, 0, err
	}
	items, total, err := s.repo.List(ctx, ListFilter{PatientID: &p.ID, Status: status, Offset: page.Offset(), Limit: page.Size})
	if err != nil {
		return nil, 0, err
	}
	return NewResponses(items), total, nil
}

// ListForDoctor menampilkan pasien seorang dokter pada satu tanggal (default hari ini).
func (s *Service) ListForDoctor(ctx context.Context, userID uuid.UUID, dateStr string, status *Status, page httpx.Page) ([]Response, int64, error) {
	d, err := s.master.FindDoctorByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, master.ErrDoctorNotFound) {
			return nil, 0, httpx.NotFound("Profil dokter")
		}
		return nil, 0, err
	}
	date, err := s.resolveDate(dateStr)
	if err != nil {
		return nil, 0, err
	}
	items, total, err := s.repo.List(ctx, ListFilter{DoctorID: &d.ID, Date: &date, Status: status, Offset: page.Offset(), Limit: page.Size})
	if err != nil {
		return nil, 0, err
	}
	return NewResponses(items), total, nil
}

// ListForAdmin menampilkan antrian semua dokter pada satu tanggal, opsional difilter per dokter.
func (s *Service) ListForAdmin(ctx context.Context, dateStr string, doctorID *uuid.UUID, status *Status, page httpx.Page) ([]Response, int64, error) {
	date, err := s.resolveDate(dateStr)
	if err != nil {
		return nil, 0, err
	}
	items, total, err := s.repo.List(ctx, ListFilter{Date: &date, DoctorID: doctorID, Status: status, Offset: page.Offset(), Limit: page.Size})
	if err != nil {
		return nil, 0, err
	}
	return NewResponses(items), total, nil
}

// UpdateStatusByDoctor menjalankan alur pemeriksaan: check-in, mulai periksa, selesai.
func (s *Service) UpdateStatusByDoctor(ctx context.Context, userID, appointmentID uuid.UUID, next Status) (*Response, error) {
	d, err := s.master.FindDoctorByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, master.ErrDoctorNotFound) {
			return nil, httpx.NotFound("Profil dokter")
		}
		return nil, err
	}
	a, err := s.repo.FindByID(ctx, appointmentID)
	if err != nil {
		return nil, translate(err)
	}
	if a.Schedule == nil || a.Schedule.DoctorID != d.ID {
		return nil, httpx.Forbidden()
	}
	if next == StatusDone {
		// Kunjungan hanya boleh ditutup kalau rekam medisnya sudah ditulis.
		hasRecord, err := s.records.ExistsByAppointment(ctx, a.ID)
		if err != nil {
			return nil, err
		}
		if !hasRecord {
			return nil, httpx.New(httpx.CodeInvalidStatus, "Tulis rekam medis dulu sebelum menyelesaikan kunjungan")
		}
	}
	if err := a.MoveTo(next); err != nil {
		return nil, httpx.New(httpx.CodeInvalidStatus, err.Error())
	}
	if err := s.repo.Update(ctx, a); err != nil {
		return nil, err
	}
	res := NewResponse(*a)
	return &res, nil
}

// CancelByPatient membatalkan booking milik pasien sendiri; hanya boleh selama belum check-in.
func (s *Service) CancelByPatient(ctx context.Context, userID, appointmentID uuid.UUID) (*Response, error) {
	p, err := s.patients.FindByUserID(ctx, userID)
	if err != nil {
		return nil, httpx.NotFound("Profil pasien")
	}
	a, err := s.repo.FindByID(ctx, appointmentID)
	if err != nil {
		return nil, translate(err)
	}
	if a.PatientID != p.ID {
		return nil, httpx.Forbidden()
	}
	if a.Status != StatusBooked {
		return nil, httpx.New(httpx.CodeInvalidStatus,
			fmt.Sprintf("Booking berstatus %s tidak bisa dibatalkan sendiri, hubungi petugas", a.Status.Label()))
	}
	if err := a.MoveTo(StatusCancelled); err != nil {
		return nil, httpx.New(httpx.CodeInvalidStatus, err.Error())
	}
	if err := s.repo.Update(ctx, a); err != nil {
		return nil, err
	}
	res := NewResponse(*a)
	return &res, nil
}

// CheckInByCode dipakai petugas pendaftaran dan kiosk: pindai kode booking, pasien masuk antrian.
func (s *Service) CheckInByCode(ctx context.Context, code string) (*Response, error) {
	a, err := s.repo.FindByCode(ctx, strings.ToUpper(strings.TrimSpace(code)))
	if err != nil {
		return nil, translate(err)
	}
	if !a.IsOn(s.today()) {
		return nil, httpx.New(httpx.CodeScheduleMismatch,
			fmt.Sprintf("Booking ini untuk tanggal %s, bukan hari ini", a.DateString()))
	}
	if err := a.MoveTo(StatusCheckedIn); err != nil {
		return nil, httpx.New(httpx.CodeInvalidStatus, err.Error())
	}
	if err := s.repo.Update(ctx, a); err != nil {
		return nil, err
	}
	res := NewResponse(*a)
	return &res, nil
}

// QueueBoard merangkum antrian satu slot: nomor yang sedang diperiksa dan yang masih menunggu.
func (s *Service) QueueBoard(ctx context.Context, scheduleID uuid.UUID, dateStr string) (*QueueBoardResponse, error) {
	date, err := s.resolveDate(dateStr)
	if err != nil {
		return nil, err
	}
	if _, err := s.master.FindScheduleByID(ctx, scheduleID); err != nil {
		if errors.Is(err, master.ErrScheduleNotFound) {
			return nil, httpx.NotFound("Jadwal")
		}
		return nil, err
	}
	items, _, err := s.repo.List(ctx, ListFilter{ScheduleID: &scheduleID, Date: &date, Offset: 0, Limit: 500})
	if err != nil {
		return nil, err
	}
	board := &QueueBoardResponse{ScheduleID: scheduleID, Date: model.FormatDate(date), Waiting: []int{}}
	for _, a := range items {
		if !a.Status.IsActive() {
			continue
		}
		board.Total++
		switch {
		case a.Status == StatusInProgress:
			if a.QueueNo > board.NowServing {
				board.NowServing = a.QueueNo
			}
		case a.Status == StatusDone:
			board.Done++
		case a.Status.IsWaiting():
			board.Waiting = append(board.Waiting, a.QueueNo)
		}
	}
	return board, nil
}

func (s *Service) resolveDate(dateStr string) (time.Time, error) {
	if strings.TrimSpace(dateStr) == "" {
		return s.today(), nil
	}
	date, err := model.ParseDate(dateStr)
	if err != nil {
		return time.Time{}, httpx.Validation(err.Error())
	}
	return date, nil
}

func isoWeekday(date time.Time) int {
	day := int(date.Weekday())
	if day == 0 {
		return 7
	}
	return day
}

func translate(err error) error {
	if errors.Is(err, ErrNotFound) {
		return httpx.NotFound("Kunjungan")
	}
	return err
}
