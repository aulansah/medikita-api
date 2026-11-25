package appointment

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aulansah/medikita-api/internal/httpx"
	"github.com/aulansah/medikita-api/internal/module/master"
	"github.com/aulansah/medikita-api/internal/security"
)

// assertCode memastikan error yang keluar adalah AppError dengan kode bisnis tertentu,
// karena kode itulah yang dipakai klien mobile untuk menentukan pesan ke pengguna.
func assertCode(t *testing.T, err error, want string) *httpx.AppError {
	t.Helper()
	require.Error(t, err)
	appErr, ok := httpx.As(err)
	require.True(t, ok, "error harus AppError, dapat %T: %v", err, err)
	assert.Equal(t, want, appErr.Code)
	return appErr
}

func TestBookSukses(t *testing.T) {
	f := newFixture()
	res, err := f.svc.Book(context.Background(), f.userID, CreateRequest{
		ScheduleID: f.schedule.ID,
		Date:       "2026-11-25", // Rabu, sesuai jadwal
		Complaint:  "  Demam 2 hari  ",
	})
	require.NoError(t, err)

	assert.Equal(t, 1, res.QueueNo, "pasien pertama mendapat nomor 1")
	assert.Equal(t, StatusBooked, res.Status)
	assert.Equal(t, "Terdaftar", res.StatusLabel)
	assert.Equal(t, "2026-11-25", res.Date)
	assert.Equal(t, BuildCode(dateOf(2026, time.November, 25), f.schedule.ID, 1), res.Code)
	require.NotNil(t, res.Complaint)
	assert.Equal(t, "Demam 2 hari", *res.Complaint, "keluhan dirapikan dari spasi")

	assert.Equal(t, 1, f.tx.calls, "booking harus dibungkus satu transaksi")
	assert.Equal(t, 1, f.master.lockCalls, "baris jadwal harus dikunci sebelum menghitung kuota")
	assert.Equal(t, f.schedule.ID, f.master.lockedLast)
}

func TestBookNomorAntrianBerurutanDanTidakDipakaiUlang(t *testing.T) {
	f := newFixture()
	f.schedule.Quota = 5

	// Pasien lain sudah booking nomor 1 lalu membatalkannya.
	other := &Appointment{PatientID: uuid.New(), ScheduleID: f.schedule.ID,
		AppointmentDate: dateOf(2026, time.November, 25), QueueNo: 1, Status: StatusCancelled}
	other.ID = uuid.New()
	f.repo.items = append(f.repo.items, other)

	res, err := f.svc.Book(context.Background(), f.userID, CreateRequest{
		ScheduleID: f.schedule.ID, Date: "2026-11-25",
	})
	require.NoError(t, err)
	assert.Equal(t, 2, res.QueueNo,
		"nomor 1 yang sudah dibatalkan tidak dipakai ulang supaya unique index tidak bentrok")
}

func TestBookKuotaPenuh(t *testing.T) {
	f := newFixture()
	date := dateOf(2026, time.November, 25)
	for i := 1; i <= f.schedule.Quota; i++ {
		a := &Appointment{PatientID: uuid.New(), ScheduleID: f.schedule.ID,
			AppointmentDate: date, QueueNo: i, Status: StatusBooked}
		a.ID = uuid.New()
		f.repo.items = append(f.repo.items, a)
	}

	_, err := f.svc.Book(context.Background(), f.userID, CreateRequest{
		ScheduleID: f.schedule.ID, Date: "2026-11-25",
	})
	appErr := assertCode(t, err, httpx.CodeQuotaFull)
	assert.Equal(t, 409, appErr.HTTPStatus())
	assert.Equal(t, 0, f.repo.createCall, "tidak boleh ada baris dibuat saat kuota penuh")
}

func TestBookKuotaTidakDihitungDariBookingYangDibatalkan(t *testing.T) {
	f := newFixture()
	date := dateOf(2026, time.November, 25)
	for i := 1; i <= 2; i++ {
		a := &Appointment{PatientID: uuid.New(), ScheduleID: f.schedule.ID,
			AppointmentDate: date, QueueNo: i, Status: StatusCancelled}
		a.ID = uuid.New()
		f.repo.items = append(f.repo.items, a)
	}

	res, err := f.svc.Book(context.Background(), f.userID, CreateRequest{
		ScheduleID: f.schedule.ID, Date: "2026-11-25",
	})
	require.NoError(t, err, "kuota kembali tersedia setelah dibatalkan")
	assert.Equal(t, 3, res.QueueNo)
}

func TestBookDobelDiSlotYangSama(t *testing.T) {
	f := newFixture()
	existing := &Appointment{PatientID: f.patient.ID, ScheduleID: f.schedule.ID,
		AppointmentDate: dateOf(2026, time.November, 25), QueueNo: 1, Status: StatusBooked}
	existing.ID = uuid.New()
	f.repo.items = append(f.repo.items, existing)

	_, err := f.svc.Book(context.Background(), f.userID, CreateRequest{
		ScheduleID: f.schedule.ID, Date: "2026-11-25",
	})
	assertCode(t, err, httpx.CodeDuplicateBooking)
}

func TestBookTanggalLewat(t *testing.T) {
	f := newFixture()
	_, err := f.svc.Book(context.Background(), f.userID, CreateRequest{
		ScheduleID: f.schedule.ID, Date: "2026-11-18", // Rabu, tapi minggu lalu
	})
	appErr := assertCode(t, err, httpx.CodeDateInPast)
	assert.Equal(t, 422, appErr.HTTPStatus())
}

func TestBookHariIniMasihBoleh(t *testing.T) {
	f := newFixture()
	_, err := f.svc.Book(context.Background(), f.userID, CreateRequest{
		ScheduleID: f.schedule.ID, Date: "2026-11-25",
	})
	require.NoError(t, err, "jam 09:30 masih boleh booking untuk hari ini")
}

func TestBookHariTidakSesuaiJadwal(t *testing.T) {
	f := newFixture()
	_, err := f.svc.Book(context.Background(), f.userID, CreateRequest{
		ScheduleID: f.schedule.ID, Date: "2026-11-26", // Kamis, jadwal hanya Rabu
	})
	appErr := assertCode(t, err, httpx.CodeScheduleMismatch)
	assert.Contains(t, appErr.Message, "Kamis")
}

func TestBookJadwalNonaktif(t *testing.T) {
	f := newFixture()
	f.schedule.IsActive = false
	_, err := f.svc.Book(context.Background(), f.userID, CreateRequest{
		ScheduleID: f.schedule.ID, Date: "2026-11-25",
	})
	assertCode(t, err, httpx.CodeConflict)
}

func TestBookDokterNonaktif(t *testing.T) {
	f := newFixture()
	f.doctor.IsActive = false
	_, err := f.svc.Book(context.Background(), f.userID, CreateRequest{
		ScheduleID: f.schedule.ID, Date: "2026-11-25",
	})
	assertCode(t, err, httpx.CodeConflict)
}

func TestBookJadwalTidakAda(t *testing.T) {
	f := newFixture()
	_, err := f.svc.Book(context.Background(), f.userID, CreateRequest{
		ScheduleID: uuid.New(), Date: "2026-11-25",
	})
	assertCode(t, err, httpx.CodeNotFound)
}

func TestBookTanggalTidakValid(t *testing.T) {
	f := newFixture()
	_, err := f.svc.Book(context.Background(), f.userID, CreateRequest{
		ScheduleID: f.schedule.ID, Date: "25-11-2026",
	})
	assertCode(t, err, httpx.CodeValidation)
}

func TestBookTanpaProfilPasien(t *testing.T) {
	f := newFixture()
	_, err := f.svc.Book(context.Background(), uuid.New(), CreateRequest{
		ScheduleID: f.schedule.ID, Date: "2026-11-25",
	})
	assertCode(t, err, httpx.CodeNotFound)
}

func TestBookIdempotencyMengembalikanBookingYangSama(t *testing.T) {
	f := newFixture()
	req := CreateRequest{ScheduleID: f.schedule.ID, Date: "2026-11-25", IdempotencyKey: "abc-123"}

	first, err := f.svc.Book(context.Background(), f.userID, req)
	require.NoError(t, err)

	second, err := f.svc.Book(context.Background(), f.userID, req)
	require.NoError(t, err, "request ulang tidak boleh error DUPLICATE_BOOKING")

	assert.Equal(t, first.ID, second.ID)
	assert.Equal(t, first.QueueNo, second.QueueNo)
	assert.Equal(t, 1, f.repo.createCall, "hanya satu baris yang benar-benar dibuat")
}

func TestUpdateStatusOlehDokter(t *testing.T) {
	f := newFixture()
	a := &Appointment{PatientID: f.patient.ID, ScheduleID: f.schedule.ID, Schedule: f.schedule,
		AppointmentDate: dateOf(2026, time.November, 25), QueueNo: 1, Status: StatusCheckedIn}
	a.ID = uuid.New()
	f.repo.items = append(f.repo.items, a)

	res, err := f.svc.UpdateStatusByDoctor(context.Background(), f.doctorUA, a.ID, StatusInProgress)
	require.NoError(t, err)
	assert.Equal(t, StatusInProgress, res.Status)
}

func TestSelesaiButuhRekamMedis(t *testing.T) {
	f := newFixture()
	a := &Appointment{PatientID: f.patient.ID, ScheduleID: f.schedule.ID, Schedule: f.schedule,
		AppointmentDate: dateOf(2026, time.November, 25), QueueNo: 1, Status: StatusInProgress}
	a.ID = uuid.New()
	f.repo.items = append(f.repo.items, a)

	f.records.has = false
	_, err := f.svc.UpdateStatusByDoctor(context.Background(), f.doctorUA, a.ID, StatusDone)
	appErr := assertCode(t, err, httpx.CodeInvalidStatus)
	assert.Contains(t, appErr.Message, "rekam medis")
	assert.Equal(t, StatusInProgress, a.Status, "status tidak berubah saat rekam medis belum ada")

	f.records.has = true
	res, err := f.svc.UpdateStatusByDoctor(context.Background(), f.doctorUA, a.ID, StatusDone)
	require.NoError(t, err)
	assert.Equal(t, StatusDone, res.Status)
}

func TestDokterLainTidakBolehUbahStatus(t *testing.T) {
	f := newFixture()
	a := &Appointment{PatientID: f.patient.ID, ScheduleID: f.schedule.ID, Schedule: f.schedule,
		AppointmentDate: dateOf(2026, time.November, 25), QueueNo: 1, Status: StatusCheckedIn}
	a.ID = uuid.New()
	f.repo.items = append(f.repo.items, a)

	// Dokter lain: punya profil dokter, tapi bukan pemilik jadwal ini.
	otherUser := uuid.New()
	other := &master.Doctor{UserID: otherUser, PolyclinicID: f.doctor.PolyclinicID,
		Name: "dr. Bima", Specialization: "Umum", IsActive: true}
	other.ID = uuid.New()
	f.master.addDoctor(other)

	_, err := f.svc.UpdateStatusByDoctor(context.Background(), otherUser, a.ID, StatusInProgress)
	assertCode(t, err, httpx.CodeForbidden)
}

func TestCancelHanyaDariStatusBooked(t *testing.T) {
	f := newFixture()
	a := &Appointment{PatientID: f.patient.ID, ScheduleID: f.schedule.ID, Schedule: f.schedule,
		AppointmentDate: dateOf(2026, time.November, 25), QueueNo: 1, Status: StatusBooked}
	a.ID = uuid.New()
	f.repo.items = append(f.repo.items, a)

	res, err := f.svc.CancelByPatient(context.Background(), f.userID, a.ID)
	require.NoError(t, err)
	assert.Equal(t, StatusCancelled, res.Status)

	// Sudah check-in: pembatalan sendiri ditolak, harus lewat petugas.
	a.Status = StatusCheckedIn
	_, err = f.svc.CancelByPatient(context.Background(), f.userID, a.ID)
	appErr := assertCode(t, err, httpx.CodeInvalidStatus)
	assert.Contains(t, appErr.Message, "petugas")
}

func TestCancelMilikOrangLain(t *testing.T) {
	f := newFixture()
	a := &Appointment{PatientID: uuid.New(), ScheduleID: f.schedule.ID, Schedule: f.schedule,
		AppointmentDate: dateOf(2026, time.November, 25), QueueNo: 1, Status: StatusBooked}
	a.ID = uuid.New()
	f.repo.items = append(f.repo.items, a)

	_, err := f.svc.CancelByPatient(context.Background(), f.userID, a.ID)
	assertCode(t, err, httpx.CodeForbidden)
}

func TestCheckInByCode(t *testing.T) {
	f := newFixture()
	code := BuildCode(dateOf(2026, time.November, 25), f.schedule.ID, 1)
	a := &Appointment{Code: code, PatientID: f.patient.ID, ScheduleID: f.schedule.ID, Schedule: f.schedule,
		AppointmentDate: dateOf(2026, time.November, 25), QueueNo: 1, Status: StatusBooked}
	a.ID = uuid.New()
	f.repo.items = append(f.repo.items, a)

	res, err := f.svc.CheckInByCode(context.Background(), "  "+code+"  ")
	require.NoError(t, err, "kode dirapikan dari spasi sebelum dicari")
	assert.Equal(t, StatusCheckedIn, res.Status)

	// Check-in kedua ditolak karena statusnya sudah pindah.
	_, err = f.svc.CheckInByCode(context.Background(), code)
	assertCode(t, err, httpx.CodeInvalidStatus)
}

func TestCheckInBukanHariIni(t *testing.T) {
	f := newFixture()
	code := BuildCode(dateOf(2026, time.December, 2), f.schedule.ID, 1)
	a := &Appointment{Code: code, PatientID: f.patient.ID, ScheduleID: f.schedule.ID, Schedule: f.schedule,
		AppointmentDate: dateOf(2026, time.December, 2), QueueNo: 1, Status: StatusBooked}
	a.ID = uuid.New()
	f.repo.items = append(f.repo.items, a)

	_, err := f.svc.CheckInByCode(context.Background(), code)
	appErr := assertCode(t, err, httpx.CodeScheduleMismatch)
	assert.Contains(t, appErr.Message, "2026-12-02")
}

func TestCheckInKodeTidakDikenal(t *testing.T) {
	f := newFixture()
	_, err := f.svc.CheckInByCode(context.Background(), "MDK-20261125-0000-001")
	assertCode(t, err, httpx.CodeNotFound)
}

func TestQueueBoard(t *testing.T) {
	f := newFixture()
	date := dateOf(2026, time.November, 25)
	statuses := []Status{StatusDone, StatusInProgress, StatusCheckedIn, StatusBooked, StatusCancelled}
	for i, st := range statuses {
		a := &Appointment{PatientID: uuid.New(), ScheduleID: f.schedule.ID, Schedule: f.schedule,
			AppointmentDate: date, QueueNo: i + 1, Status: st}
		a.ID = uuid.New()
		f.repo.items = append(f.repo.items, a)
	}

	board, err := f.svc.QueueBoard(context.Background(), f.schedule.ID, "")
	require.NoError(t, err, "tanggal kosong berarti hari ini")

	assert.Equal(t, "2026-11-25", board.Date)
	assert.Equal(t, 2, board.NowServing, "nomor 2 sedang diperiksa")
	assert.Equal(t, []int{3, 4}, board.Waiting)
	assert.Equal(t, 1, board.Done)
	assert.Equal(t, 4, board.Total, "yang dibatalkan tidak ikut dihitung")
}

func TestQueueBoardJadwalTidakAda(t *testing.T) {
	f := newFixture()
	_, err := f.svc.QueueBoard(context.Background(), uuid.New(), "")
	assertCode(t, err, httpx.CodeNotFound)
}

func TestGetAksesPerRole(t *testing.T) {
	f := newFixture()
	a := &Appointment{PatientID: f.patient.ID, ScheduleID: f.schedule.ID, Schedule: f.schedule,
		AppointmentDate: dateOf(2026, time.November, 25), QueueNo: 1, Status: StatusBooked}
	a.ID = uuid.New()
	f.repo.items = append(f.repo.items, a)

	ctx := context.Background()

	_, err := f.svc.Get(ctx, security.Claims{UserID: f.userID, Role: security.RolePatient}, a.ID)
	require.NoError(t, err, "pasien boleh melihat booking miliknya")

	_, err = f.svc.Get(ctx, security.Claims{UserID: f.doctorUA, Role: security.RoleDoctor}, a.ID)
	require.NoError(t, err, "dokter boleh melihat pasien di jadwalnya")

	_, err = f.svc.Get(ctx, security.Claims{UserID: uuid.New(), Role: security.RoleAdmin}, a.ID)
	require.NoError(t, err, "admin boleh melihat semua")

	_, err = f.svc.Get(ctx, security.Claims{UserID: uuid.New(), Role: security.RolePatient}, a.ID)
	assertCode(t, err, httpx.CodeForbidden)

	_, err = f.svc.Get(ctx, security.Claims{UserID: uuid.New(), Role: security.RoleDoctor}, a.ID)
	assertCode(t, err, httpx.CodeForbidden)
}

func TestListMine(t *testing.T) {
	f := newFixture()
	date := dateOf(2026, time.November, 25)
	mine := &Appointment{PatientID: f.patient.ID, ScheduleID: f.schedule.ID, Schedule: f.schedule,
		AppointmentDate: date, QueueNo: 1, Status: StatusBooked}
	mine.ID = uuid.New()
	others := &Appointment{PatientID: uuid.New(), ScheduleID: f.schedule.ID, Schedule: f.schedule,
		AppointmentDate: date, QueueNo: 2, Status: StatusBooked}
	others.ID = uuid.New()
	f.repo.items = append(f.repo.items, mine, others)

	items, total, err := f.svc.ListMine(context.Background(), f.userID, nil, httpx.Page{Number: 1, Size: 20})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, items, 1)
	assert.Equal(t, mine.ID, items[0].ID)
}
