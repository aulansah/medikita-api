package medicalrecord

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/aulansah/medikita-api/internal/database"
	"github.com/aulansah/medikita-api/internal/httpx"
	"github.com/aulansah/medikita-api/internal/module/appointment"
	"github.com/aulansah/medikita-api/internal/module/master"
	"github.com/aulansah/medikita-api/internal/module/patient"
	"github.com/aulansah/medikita-api/internal/security"
)

type Service struct {
	repo         Repository
	appointments appointment.Repository
	master       master.Repository
	patients     patient.Repository
	tx           database.TxManager
	log          *zap.Logger
}

func NewService(repo Repository, appointments appointment.Repository, masterRepo master.Repository,
	patients patient.Repository, tx database.TxManager, log *zap.Logger) *Service {
	return &Service{repo: repo, appointments: appointments, master: masterRepo, patients: patients, tx: tx, log: log}
}

// ExistsByAppointment memenuhi kontrak appointment.MedicalRecordChecker.
func (s *Service) ExistsByAppointment(ctx context.Context, appointmentID uuid.UUID) (bool, error) {
	return s.repo.ExistsByAppointment(ctx, appointmentID)
}

// Create menulis rekam medis. Hanya dokter yang menangani, dan hanya saat pemeriksaan berjalan.
func (s *Service) Create(ctx context.Context, doctorUserID, appointmentID uuid.UUID, req CreateRecordRequest) (*RecordResponse, error) {
	appt, err := s.ownedAppointment(ctx, doctorUserID, appointmentID)
	if err != nil {
		return nil, err
	}
	if appt.Status != appointment.StatusInProgress {
		return nil, httpx.New(httpx.CodeInvalidStatus,
			"Rekam medis hanya bisa ditulis saat kunjungan berstatus "+appointment.StatusInProgress.Label())
	}
	exists, err := s.repo.ExistsByAppointment(ctx, appointmentID)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, httpx.New(httpx.CodeConflict, "Rekam medis untuk kunjungan ini sudah ada")
	}
	rec := &MedicalRecord{AppointmentID: appointmentID, Diagnosis: strings.TrimSpace(req.Diagnosis)}
	rec.Anamnesis = optional(req.Anamnesis)
	rec.ICD10Code = optional(req.ICD10Code)
	rec.Notes = optional(req.Notes)
	if err := s.repo.Create(ctx, rec); err != nil {
		return nil, err
	}
	res := NewRecordResponse(*rec)
	return &res, nil
}

// CreatePrescription menambahkan e-resep pada rekam medis kunjungan tersebut.
func (s *Service) CreatePrescription(ctx context.Context, doctorUserID, appointmentID uuid.UUID, req CreatePrescriptionRequest) (*PrescriptionResponse, error) {
	if _, err := s.ownedAppointment(ctx, doctorUserID, appointmentID); err != nil {
		return nil, err
	}
	rec, err := s.repo.FindByAppointment(ctx, appointmentID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, httpx.New(httpx.CodeInvalidStatus, "Tulis rekam medis dulu sebelum membuat resep")
		}
		return nil, err
	}
	if existing, err := s.repo.FindPrescriptionByRecord(ctx, rec.ID); err == nil && existing != nil {
		return nil, httpx.New(httpx.CodeConflict, "Resep untuk kunjungan ini sudah dibuat")
	} else if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}

	ids := make([]uuid.UUID, 0, len(req.Items))
	for _, item := range req.Items {
		ids = append(ids, item.MedicineID)
	}
	medicines, err := s.master.FindMedicinesByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	known := make(map[uuid.UUID]struct{}, len(medicines))
	for _, m := range medicines {
		known[m.ID] = struct{}{}
	}
	for _, item := range req.Items {
		if _, ok := known[item.MedicineID]; !ok {
			return nil, httpx.NotFound("Obat " + item.MedicineID.String())
		}
	}

	p := &Prescription{MedicalRecordID: rec.ID, Notes: optional(req.Notes)}
	for _, item := range req.Items {
		p.Items = append(p.Items, PrescriptionItem{
			MedicineID:   item.MedicineID,
			Dosage:       strings.TrimSpace(item.Dosage),
			Quantity:     item.Quantity,
			Instructions: optional(item.Instructions),
		})
	}
	if err := s.repo.CreatePrescription(ctx, p); err != nil {
		return nil, err
	}
	saved, err := s.repo.FindPrescriptionByRecord(ctx, rec.ID)
	if err != nil {
		return nil, err
	}
	res := NewPrescriptionResponse(*saved)
	return &res, nil
}

// Get memeriksa akses: pasien pemilik, dokter yang menangani, atau admin.
func (s *Service) Get(ctx context.Context, actor security.Claims, recordID uuid.UUID) (*RecordResponse, error) {
	rec, err := s.repo.FindByID(ctx, recordID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, httpx.NotFound("Rekam medis")
		}
		return nil, err
	}
	appt, err := s.appointments.FindByID(ctx, rec.AppointmentID)
	if err != nil {
		return nil, err
	}
	switch actor.Role {
	case security.RoleAdmin:
	case security.RolePatient:
		p, err := s.patients.FindByUserID(ctx, actor.UserID)
		if err != nil || appt.PatientID != p.ID {
			return nil, httpx.Forbidden()
		}
	case security.RoleDoctor:
		d, err := s.master.FindDoctorByUserID(ctx, actor.UserID)
		if err != nil || appt.Schedule == nil || appt.Schedule.DoctorID != d.ID {
			return nil, httpx.Forbidden()
		}
	default:
		return nil, httpx.Forbidden()
	}
	res := NewRecordResponse(*rec)
	return &res, nil
}

// ownedAppointment memastikan kunjungan memang ditangani dokter yang sedang login.
func (s *Service) ownedAppointment(ctx context.Context, doctorUserID, appointmentID uuid.UUID) (*appointment.Appointment, error) {
	d, err := s.master.FindDoctorByUserID(ctx, doctorUserID)
	if err != nil {
		if errors.Is(err, master.ErrDoctorNotFound) {
			return nil, httpx.NotFound("Profil dokter")
		}
		return nil, err
	}
	appt, err := s.appointments.FindByID(ctx, appointmentID)
	if err != nil {
		if errors.Is(err, appointment.ErrNotFound) {
			return nil, httpx.NotFound("Kunjungan")
		}
		return nil, err
	}
	if appt.Schedule == nil || appt.Schedule.DoctorID != d.ID {
		return nil, httpx.Forbidden()
	}
	return appt, nil
}

func optional(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}
