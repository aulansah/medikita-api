package appointment

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/aulansah/medikita-api/internal/model"
	"github.com/aulansah/medikita-api/internal/module/master"
	"github.com/aulansah/medikita-api/internal/module/patient"
)

// Fake di sini sengaja ditulis tangan, bukan hasil generator mock. Interface repository
// hanya dipakai di satu service, jadi struct in-memory lebih mudah dibaca saat review
// dan sekaligus menguji perilaku penyimpanan (nomor antrian, kuota) secara nyata.

var errNotImplemented = errors.New("tidak dipakai di test ini")

// ---------- appointment repository ----------

type fakeRepo struct {
	items      []*Appointment
	createErr  error
	createCall int
}

func newFakeRepo(items ...*Appointment) *fakeRepo {
	return &fakeRepo{items: items}
}

func (r *fakeRepo) Create(_ context.Context, a *Appointment) error {
	r.createCall++
	if r.createErr != nil {
		return r.createErr
	}
	if a.ID == uuid.Nil {
		a.ID = uuid.New()
	}
	a.CreatedAt = time.Now().UTC()
	copied := *a
	r.items = append(r.items, &copied)
	return nil
}

func (r *fakeRepo) Update(_ context.Context, a *Appointment) error {
	for _, it := range r.items {
		if it.ID == a.ID {
			it.Status = a.Status
			return nil
		}
	}
	return ErrNotFound
}

func (r *fakeRepo) FindByID(_ context.Context, id uuid.UUID) (*Appointment, error) {
	for _, it := range r.items {
		if it.ID == id {
			return it, nil
		}
	}
	return nil, ErrNotFound
}

func (r *fakeRepo) FindByCode(_ context.Context, code string) (*Appointment, error) {
	for _, it := range r.items {
		if it.Code == code {
			return it, nil
		}
	}
	return nil, ErrNotFound
}

func (r *fakeRepo) FindByIdempotencyKey(_ context.Context, patientID uuid.UUID, key string) (*Appointment, error) {
	for _, it := range r.items {
		if it.PatientID == patientID && it.IdempotencyKey != nil && *it.IdempotencyKey == key {
			return it, nil
		}
	}
	return nil, ErrNotFound
}

func (r *fakeRepo) List(_ context.Context, f ListFilter) ([]Appointment, int64, error) {
	var out []Appointment
	for _, it := range r.items {
		if f.PatientID != nil && it.PatientID != *f.PatientID {
			continue
		}
		if f.ScheduleID != nil && it.ScheduleID != *f.ScheduleID {
			continue
		}
		if f.Date != nil && !it.IsOn(*f.Date) {
			continue
		}
		if f.Status != nil && it.Status != *f.Status {
			continue
		}
		out = append(out, *it)
	}
	return out, int64(len(out)), nil
}

func (r *fakeRepo) CountActiveBySlot(_ context.Context, scheduleID uuid.UUID, date time.Time) (int64, error) {
	var n int64
	for _, it := range r.items {
		if it.ScheduleID == scheduleID && it.IsOn(date) && it.Status.IsActive() {
			n++
		}
	}
	return n, nil
}

func (r *fakeRepo) MaxQueueNo(_ context.Context, scheduleID uuid.UUID, date time.Time) (int, error) {
	max := 0
	for _, it := range r.items {
		// Ikut menghitung yang dibatalkan, sama seperti query asli.
		if it.ScheduleID == scheduleID && it.IsOn(date) && it.QueueNo > max {
			max = it.QueueNo
		}
	}
	return max, nil
}

func (r *fakeRepo) ExistsActiveForPatientSlot(_ context.Context, patientID, scheduleID uuid.UUID, date time.Time) (bool, error) {
	for _, it := range r.items {
		if it.PatientID == patientID && it.ScheduleID == scheduleID && it.IsOn(date) && it.Status.IsActive() {
			return true, nil
		}
	}
	return false, nil
}

// ---------- master repository ----------

type fakeMaster struct {
	schedules  map[uuid.UUID]*master.Schedule
	doctors    map[uuid.UUID]*master.Doctor
	byUser     map[uuid.UUID]*master.Doctor
	lockCalls  int
	lockedLast uuid.UUID
}

func newFakeMaster() *fakeMaster {
	return &fakeMaster{
		schedules: map[uuid.UUID]*master.Schedule{},
		doctors:   map[uuid.UUID]*master.Doctor{},
		byUser:    map[uuid.UUID]*master.Doctor{},
	}
}

func (m *fakeMaster) addDoctor(d *master.Doctor) *master.Doctor {
	m.doctors[d.ID] = d
	m.byUser[d.UserID] = d
	return d
}

func (m *fakeMaster) addSchedule(s *master.Schedule) *master.Schedule {
	m.schedules[s.ID] = s
	return s
}

func (m *fakeMaster) FindScheduleByID(_ context.Context, id uuid.UUID) (*master.Schedule, error) {
	if s, ok := m.schedules[id]; ok {
		return s, nil
	}
	return nil, master.ErrScheduleNotFound
}

func (m *fakeMaster) LockSchedule(ctx context.Context, id uuid.UUID) (*master.Schedule, error) {
	m.lockCalls++
	m.lockedLast = id
	return m.FindScheduleByID(ctx, id)
}

func (m *fakeMaster) FindDoctorByID(_ context.Context, id uuid.UUID) (*master.Doctor, error) {
	if d, ok := m.doctors[id]; ok {
		return d, nil
	}
	return nil, master.ErrDoctorNotFound
}

func (m *fakeMaster) FindDoctorByUserID(_ context.Context, userID uuid.UUID) (*master.Doctor, error) {
	if d, ok := m.byUser[userID]; ok {
		return d, nil
	}
	return nil, master.ErrDoctorNotFound
}

func (m *fakeMaster) ListPolyclinics(context.Context) ([]master.Polyclinic, error) {
	return nil, errNotImplemented
}

func (m *fakeMaster) FindPolyclinicByID(context.Context, uuid.UUID) (*master.Polyclinic, error) {
	return nil, errNotImplemented
}

func (m *fakeMaster) ListDoctors(context.Context, master.DoctorFilter) ([]master.Doctor, int64, error) {
	return nil, 0, errNotImplemented
}

func (m *fakeMaster) CreateDoctor(context.Context, *master.Doctor) error { return errNotImplemented }
func (m *fakeMaster) UpdateDoctor(context.Context, *master.Doctor) error { return errNotImplemented }

func (m *fakeMaster) ListSchedules(context.Context, uuid.UUID, bool) ([]master.Schedule, error) {
	return nil, errNotImplemented
}

func (m *fakeMaster) ListSchedulesByDay(context.Context, uuid.UUID, int) ([]master.Schedule, error) {
	return nil, errNotImplemented
}

func (m *fakeMaster) CreateSchedule(context.Context, *master.Schedule) error {
	return errNotImplemented
}

func (m *fakeMaster) UpdateSchedule(context.Context, *master.Schedule) error {
	return errNotImplemented
}

func (m *fakeMaster) HasOverlappingSchedule(context.Context, uuid.UUID, int, string, string, *uuid.UUID) (bool, error) {
	return false, errNotImplemented
}

func (m *fakeMaster) SearchMedicines(context.Context, string, int, int) ([]master.Medicine, int64, error) {
	return nil, 0, errNotImplemented
}

func (m *fakeMaster) FindMedicinesByIDs(context.Context, []uuid.UUID) ([]master.Medicine, error) {
	return nil, errNotImplemented
}

// ---------- patient repository ----------

type fakePatients struct {
	byUser map[uuid.UUID]*patient.Patient
}

func newFakePatients() *fakePatients {
	return &fakePatients{byUser: map[uuid.UUID]*patient.Patient{}}
}

func (p *fakePatients) add(pt *patient.Patient) *patient.Patient {
	p.byUser[pt.UserID] = pt
	return pt
}

func (p *fakePatients) FindByUserID(_ context.Context, userID uuid.UUID) (*patient.Patient, error) {
	if pt, ok := p.byUser[userID]; ok {
		return pt, nil
	}
	return nil, patient.ErrNotFound
}

func (p *fakePatients) FindByID(_ context.Context, id uuid.UUID) (*patient.Patient, error) {
	for _, pt := range p.byUser {
		if pt.ID == id {
			return pt, nil
		}
	}
	return nil, patient.ErrNotFound
}

func (p *fakePatients) Create(context.Context, *patient.Patient) error { return errNotImplemented }
func (p *fakePatients) Update(context.Context, *patient.Patient) error { return errNotImplemented }
func (p *fakePatients) ExistsByNIK(context.Context, string) (bool, error) {
	return false, errNotImplemented
}

// ---------- medical record checker & tx manager ----------

type fakeRecords struct{ has bool }

func (f *fakeRecords) ExistsByAppointment(context.Context, uuid.UUID) (bool, error) {
	return f.has, nil
}

// directTx menjalankan fungsi tanpa transaksi sungguhan; perilaku transaksional
// (rollback, locking) diuji di test integrasi dengan Postgres asli.
type directTx struct{ calls int }

func (t *directTx) Do(ctx context.Context, fn func(ctx context.Context) error) error {
	t.calls++
	return fn(ctx)
}

// ---------- helper ----------

type fixture struct {
	svc      *Service
	repo     *fakeRepo
	master   *fakeMaster
	patients *fakePatients
	records  *fakeRecords
	tx       *directTx

	patient  *patient.Patient
	doctor   *master.Doctor
	schedule *master.Schedule
	userID   uuid.UUID
	doctorUA uuid.UUID
}

// newFixture menyiapkan satu dokter aktif dengan jadwal Rabu 08:00-12:00 kuota 2,
// satu pasien, dan jam sistem dipaku ke Rabu 25 November 2026.
func newFixture(items ...*Appointment) *fixture {
	repo := newFakeRepo(items...)
	m := newFakeMaster()
	patients := newFakePatients()
	records := &fakeRecords{}
	tx := &directTx{}

	userID := uuid.New()
	doctorUserID := uuid.New()
	poly := &master.Polyclinic{Code: "ANAK", Name: "Poliklinik Anak"}
	poly.ID = uuid.New()
	doctor := &master.Doctor{UserID: doctorUserID, PolyclinicID: poly.ID, Name: "dr. Sari",
		Specialization: "Anak", IsActive: true, Polyclinic: poly}
	doctor.ID = uuid.New()
	m.addDoctor(doctor)

	schedule := &master.Schedule{DoctorID: doctor.ID, DayOfWeek: 3,
		StartTime: model.MustParseClock("08:00"), EndTime: model.MustParseClock("12:00"),
		Quota: 2, IsActive: true, Doctor: doctor}
	schedule.ID = uuid.New()
	m.addSchedule(schedule)

	pt := &patient.Patient{UserID: userID, NIK: "3201010101010001", Name: "Budi Santoso"}
	pt.ID = uuid.New()
	patients.add(pt)

	svc := NewService(repo, m, patients, records, tx, zap.NewNop()).WithClock(fixedNow)
	return &fixture{svc: svc, repo: repo, master: m, patients: patients, records: records, tx: tx,
		patient: pt, doctor: doctor, schedule: schedule, userID: userID, doctorUA: doctorUserID}
}

// fixedNow: Rabu, 25 November 2026 pukul 09:30 UTC.
func fixedNow() time.Time {
	return time.Date(2026, 11, 25, 9, 30, 0, 0, time.UTC)
}

func dateOf(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
