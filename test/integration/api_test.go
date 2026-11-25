//go:build integration

package integration

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aulansah/medikita-api/internal/httpx"
)

func TestHealthEndpoints(t *testing.T) {
	res := do(t, http.MethodGet, "/healthz", "", nil)
	assert.Equal(t, http.StatusOK, res.Status)

	// readyz ikut mengecek Postgres dan Redis; kalau hijau berarti infrastruktur test siap.
	res = do(t, http.MethodGet, "/readyz", "", nil)
	assert.Equal(t, http.StatusOK, res.Status, res.Raw)
}

func TestOpenAPIDanSwagger(t *testing.T) {
	res := do(t, http.MethodGet, "/openapi.yaml", "", nil)
	assert.Equal(t, http.StatusOK, res.Status)
	assert.Contains(t, res.Raw, "openapi:")

	res = do(t, http.MethodGet, "/docs", "", nil)
	assert.Equal(t, http.StatusOK, res.Status)
	assert.Contains(t, res.Raw, "swagger")
}

func TestRegisterLoginDanMe(t *testing.T) {
	email, pair := registerPatient(t, "me")
	assert.Equal(t, "PATIENT", pair.Role)

	res := do(t, http.MethodGet, "/api/v1/me", pair.AccessToken, nil)
	require.Equal(t, http.StatusOK, res.Status, res.Raw)

	var me struct {
		Email     string `json:"email"`
		Role      string `json:"role"`
		Name      string `json:"name"`
		PatientID string `json:"patientId"`
		BirthDate string `json:"birthDate"`
	}
	res.into(t, &me)
	assert.Equal(t, email, me.Email)
	assert.Equal(t, "PATIENT", me.Role)
	assert.NotEmpty(t, me.PatientID)
	assert.Equal(t, "1995-05-17", me.BirthDate)

	// Login dengan akun yang sama menghasilkan token baru yang juga valid.
	fresh := login(t, email, demoPassword)
	res = do(t, http.MethodGet, "/api/v1/me", fresh.AccessToken, nil)
	assert.Equal(t, http.StatusOK, res.Status)
}

func TestRegisterEmailDanNIKGanda(t *testing.T) {
	email, _ := registerPatient(t, "ganda")

	res := do(t, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"email": email, "password": demoPassword, "name": "Kembar", "nik": uniqueNIK("x"),
		"birthDate": "1990-01-01", "gender": "FEMALE", "phone": "081200000001",
	})
	assert.Equal(t, http.StatusConflict, res.Status, res.Raw)
	assert.Equal(t, httpx.CodeConflict, res.code())
}

func TestRegisterValidasi(t *testing.T) {
	res := do(t, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"email": "bukan-email", "password": "123", "name": "", "nik": "123",
		"birthDate": "17-05-1995", "gender": "L", "phone": "1",
	})
	require.Equal(t, http.StatusBadRequest, res.Status, res.Raw)
	assert.Equal(t, httpx.CodeValidation, res.code())
	assert.GreaterOrEqual(t, len(res.Body.Errors), 6, "semua field salah dilaporkan sekaligus")
}

func TestLoginPasswordSalahTidakMembocorkanEmail(t *testing.T) {
	email, _ := registerPatient(t, "bocor")

	salah := do(t, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email": email, "password": "SalahBanget123",
	})
	tidakAda := do(t, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email": "tidak-ada@test.id", "password": "SalahBanget123",
	})

	assert.Equal(t, http.StatusUnauthorized, salah.Status)
	assert.Equal(t, http.StatusUnauthorized, tidakAda.Status)
	assert.Equal(t, salah.Body.Message, tidakAda.Body.Message,
		"pesan harus sama supaya penyerang tidak bisa menebak email terdaftar")
}

func TestRefreshToken(t *testing.T) {
	_, pair := registerPatient(t, "refresh")

	res := do(t, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
		"refreshToken": pair.RefreshToken,
	})
	require.Equal(t, http.StatusOK, res.Status, res.Raw)
	var baru tokenPair
	res.into(t, &baru)
	assert.NotEmpty(t, baru.AccessToken)

	// Access token tidak boleh dipakai sebagai refresh token.
	res = do(t, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
		"refreshToken": pair.AccessToken,
	})
	assert.Equal(t, http.StatusUnauthorized, res.Status, res.Raw)
}

func TestTanpaTokenDanRoleSalah(t *testing.T) {
	res := do(t, http.MethodGet, "/api/v1/me", "", nil)
	assert.Equal(t, http.StatusUnauthorized, res.Status)
	assert.Equal(t, httpx.CodeUnauthorized, res.code())

	res = do(t, http.MethodGet, "/api/v1/me", "Bearer-aneh", nil)
	assert.Equal(t, http.StatusUnauthorized, res.Status)

	// Pasien tidak boleh menyentuh endpoint admin.
	_, pasien := registerPatient(t, "role")
	res = do(t, http.MethodGet, "/api/v1/admin/appointments", pasien.AccessToken, nil)
	assert.Equal(t, http.StatusForbidden, res.Status, res.Raw)
	assert.Equal(t, httpx.CodeForbidden, res.code())
}

func TestDataSeedTersedia(t *testing.T) {
	_, pasien := registerPatient(t, "seed")

	res := do(t, http.MethodGet, "/api/v1/polyclinics", pasien.AccessToken, nil)
	require.Equal(t, http.StatusOK, res.Status, res.Raw)
	var polis []struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	res.into(t, &polis)
	assert.GreaterOrEqual(t, len(polis), 4, "seed demo mengisi poliklinik")

	res = do(t, http.MethodGet, "/api/v1/doctors", pasien.AccessToken, nil)
	require.Equal(t, http.StatusOK, res.Status, res.Raw)
	var dokters []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	res.into(t, &dokters)
	assert.GreaterOrEqual(t, len(dokters), 3)
	require.NotNil(t, res.Body.Meta)
	assert.Equal(t, 20, res.Body.Meta.Size, "ukuran halaman default 20")
}

// createSchedule membuat jadwal baru untuk hari ini lewat endpoint admin.
func createSchedule(t *testing.T, adminToken, doctorID, start, end string, quota int) string {
	t.Helper()
	res := do(t, http.MethodPost, "/api/v1/admin/schedules", adminToken, map[string]any{
		"doctorId": doctorID, "dayOfWeek": isoWeekdayToday(),
		"startTime": start, "endTime": end, "quota": quota,
	})
	require.Equal(t, http.StatusCreated, res.Status, res.Raw)
	var schedule struct {
		ID    string `json:"id"`
		Quota int    `json:"quota"`
	}
	res.into(t, &schedule)
	require.Equal(t, quota, schedule.Quota)
	return schedule.ID
}

// createDoctor membuat akun dokter baru (user + profil dokter dalam satu transaksi).
func createDoctor(t *testing.T, adminToken, suffix string) (doctorID, email string) {
	t.Helper()
	res := do(t, http.MethodGet, "/api/v1/polyclinics", adminToken, nil)
	require.Equal(t, http.StatusOK, res.Status)
	var polis []struct {
		ID string `json:"id"`
	}
	res.into(t, &polis)
	require.NotEmpty(t, polis)

	email = fmt.Sprintf("dokter-%s@test.id", suffix)
	res = do(t, http.MethodPost, "/api/v1/admin/doctors", adminToken, map[string]any{
		"email": email, "password": demoPassword, "name": "dr. " + suffix,
		"specialization": "Umum", "polyclinicId": polis[0].ID,
	})
	require.Equal(t, http.StatusCreated, res.Status, res.Raw)
	var doctor struct {
		ID string `json:"id"`
	}
	res.into(t, &doctor)
	return doctor.ID, email
}

// TestAlurLengkapKunjungan menelusuri satu kunjungan dari booking sampai rekam medis,
// persis seperti yang dilakukan app pasien, kiosk pendaftaran, dan app dokter.
func TestAlurLengkapKunjungan(t *testing.T) {
	admin := login(t, "admin@demo.id", demoPassword)
	doctorID, doctorEmail := createDoctor(t, admin.AccessToken, "alur")
	dokter := login(t, doctorEmail, demoPassword)
	scheduleID := createSchedule(t, admin.AccessToken, doctorID, "13:00", "15:00", 5)

	_, pasien := registerPatient(t, "alur")

	// 1. Pasien melihat sisa kuota.
	res := do(t, http.MethodGet,
		fmt.Sprintf("/api/v1/doctors/%s/schedules?date=%s", doctorID, todayISO()), pasien.AccessToken, nil)
	require.Equal(t, http.StatusOK, res.Status, res.Raw)
	var availability []struct {
		ID             string `json:"id"`
		RemainingQuota int    `json:"remainingQuota"`
		Booked         int    `json:"booked"`
	}
	res.into(t, &availability)
	require.NotEmpty(t, availability)
	var found bool
	for _, a := range availability {
		if a.ID == scheduleID {
			found = true
			assert.Equal(t, 5, a.RemainingQuota)
			assert.Equal(t, 0, a.Booked)
		}
	}
	require.True(t, found, "jadwal yang baru dibuat harus muncul di ketersediaan")

	// 2. Booking.
	res = do(t, http.MethodPost, "/api/v1/appointments", pasien.AccessToken, map[string]any{
		"scheduleId": scheduleID, "date": todayISO(), "complaint": "Batuk 3 hari",
	})
	require.Equal(t, http.StatusCreated, res.Status, res.Raw)
	var appt struct {
		ID      string `json:"id"`
		Code    string `json:"code"`
		QueueNo int    `json:"queueNo"`
		Status  string `json:"status"`
	}
	res.into(t, &appt)
	assert.Equal(t, 1, appt.QueueNo)
	assert.Equal(t, "BOOKED", appt.Status)
	assert.Regexp(t, `^MDK-\d{8}-[0-9A-F]{4}-001$`, appt.Code)

	// 3. Kuota berkurang setelah booking (cache ikut di-invalidate).
	res = do(t, http.MethodGet,
		fmt.Sprintf("/api/v1/doctors/%s/schedules?date=%s", doctorID, todayISO()), pasien.AccessToken, nil)
	res.into(t, &availability)
	for _, a := range availability {
		if a.ID == scheduleID {
			assert.Equal(t, 4, a.RemainingQuota, "sisa kuota harus turun, bukan nilai cache lama")
		}
	}

	// 4. Papan antrian: satu pasien menunggu.
	res = do(t, http.MethodGet, "/api/v1/schedules/"+scheduleID+"/queue", pasien.AccessToken, nil)
	require.Equal(t, http.StatusOK, res.Status, res.Raw)
	var board struct {
		NowServing int   `json:"nowServing"`
		Waiting    []int `json:"waiting"`
		Done       int   `json:"done"`
		Total      int   `json:"total"`
	}
	res.into(t, &board)
	assert.Equal(t, 0, board.NowServing)
	assert.Equal(t, []int{1}, board.Waiting)
	assert.Equal(t, 1, board.Total)

	// 5. Petugas pendaftaran check-in lewat kode booking.
	res = do(t, http.MethodPost, "/api/v1/admin/check-in", admin.AccessToken,
		map[string]string{"code": appt.Code})
	require.Equal(t, http.StatusOK, res.Status, res.Raw)
	res.into(t, &appt)
	assert.Equal(t, "CHECKED_IN", appt.Status)

	// Check-in dua kali ditolak oleh state machine.
	res = do(t, http.MethodPost, "/api/v1/admin/check-in", admin.AccessToken,
		map[string]string{"code": appt.Code})
	assert.Equal(t, http.StatusConflict, res.Status)
	assert.Equal(t, httpx.CodeInvalidStatus, res.code())

	// 6. Dokter melihat daftar pasiennya hari ini.
	res = do(t, http.MethodGet, "/api/v1/doctor/appointments", dokter.AccessToken, nil)
	require.Equal(t, http.StatusOK, res.Status, res.Raw)
	var list []struct {
		ID      string `json:"id"`
		QueueNo int    `json:"queueNo"`
		Patient *struct {
			Name string `json:"name"`
		} `json:"patient"`
	}
	res.into(t, &list)
	require.Len(t, list, 1)
	assert.Equal(t, appt.ID, list[0].ID)
	require.NotNil(t, list[0].Patient)
	assert.Equal(t, "Pasien alur", list[0].Patient.Name)

	// 7. Dokter mulai memeriksa.
	res = do(t, http.MethodPatch, "/api/v1/doctor/appointments/"+appt.ID+"/status",
		dokter.AccessToken, map[string]string{"status": "IN_PROGRESS"})
	require.Equal(t, http.StatusOK, res.Status, res.Raw)

	// 8. Menyelesaikan tanpa rekam medis ditolak.
	res = do(t, http.MethodPatch, "/api/v1/doctor/appointments/"+appt.ID+"/status",
		dokter.AccessToken, map[string]string{"status": "DONE"})
	require.Equal(t, http.StatusConflict, res.Status, res.Raw)
	assert.Equal(t, httpx.CodeInvalidStatus, res.code())
	assert.Contains(t, res.Body.Message, "rekam medis")

	// 9. Dokter menulis rekam medis.
	res = do(t, http.MethodPost, "/api/v1/doctor/appointments/"+appt.ID+"/medical-record",
		dokter.AccessToken, map[string]string{
			"anamnesis": "Batuk kering, tanpa demam", "diagnosis": "ISPA", "icd10Code": "J06.9",
		})
	require.Equal(t, http.StatusCreated, res.Status, res.Raw)
	var record struct {
		ID        string `json:"id"`
		Diagnosis string `json:"diagnosis"`
	}
	res.into(t, &record)
	assert.Equal(t, "ISPA", record.Diagnosis)

	// 10. Resep obat.
	res = do(t, http.MethodGet, "/api/v1/medicines?q=para", dokter.AccessToken, nil)
	require.Equal(t, http.StatusOK, res.Status, res.Raw)
	var medicines []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	res.into(t, &medicines)
	require.NotEmpty(t, medicines, "pencarian obat 'para' harus menemukan parasetamol dari seed")

	res = do(t, http.MethodPost, "/api/v1/doctor/appointments/"+appt.ID+"/prescription",
		dokter.AccessToken, map[string]any{
			"notes": "Habiskan antibiotik",
			"items": []map[string]any{
				{"medicineId": medicines[0].ID, "dosage": "3x1 sesudah makan", "quantity": 10},
			},
		})
	require.Equal(t, http.StatusCreated, res.Status, res.Raw)

	// 11. Sekarang kunjungan boleh ditutup.
	res = do(t, http.MethodPatch, "/api/v1/doctor/appointments/"+appt.ID+"/status",
		dokter.AccessToken, map[string]string{"status": "DONE"})
	require.Equal(t, http.StatusOK, res.Status, res.Raw)
	res.into(t, &appt)
	assert.Equal(t, "DONE", appt.Status)

	// 12. Pasien membaca rekam medisnya, lengkap dengan resep.
	res = do(t, http.MethodGet, "/api/v1/medical-records/"+record.ID, pasien.AccessToken, nil)
	require.Equal(t, http.StatusOK, res.Status, res.Raw)
	var full struct {
		Diagnosis    string `json:"diagnosis"`
		Prescription *struct {
			Items []struct {
				Dosage   string `json:"dosage"`
				Quantity int    `json:"quantity"`
				Medicine *struct {
					Name string `json:"name"`
				} `json:"medicine"`
			} `json:"items"`
		} `json:"prescription"`
	}
	res.into(t, &full)
	assert.Equal(t, "ISPA", full.Diagnosis)
	require.NotNil(t, full.Prescription)
	require.Len(t, full.Prescription.Items, 1)
	assert.Equal(t, 10, full.Prescription.Items[0].Quantity)
	require.NotNil(t, full.Prescription.Items[0].Medicine)

	// 13. Papan antrian memperlihatkan kunjungan selesai.
	res = do(t, http.MethodGet, "/api/v1/schedules/"+scheduleID+"/queue", admin.AccessToken, nil)
	res.into(t, &board)
	assert.Equal(t, 1, board.Done)
	assert.Empty(t, board.Waiting)
}

func TestPasienLainTidakBolehMembacaKunjungan(t *testing.T) {
	admin := login(t, "admin@demo.id", demoPassword)
	doctorID, _ := createDoctor(t, admin.AccessToken, "privasi")
	scheduleID := createSchedule(t, admin.AccessToken, doctorID, "15:30", "16:30", 3)

	_, pemilik := registerPatient(t, "privasi-a")
	_, orangLain := registerPatient(t, "privasi-b")

	res := do(t, http.MethodPost, "/api/v1/appointments", pemilik.AccessToken, map[string]any{
		"scheduleId": scheduleID, "date": todayISO(),
	})
	require.Equal(t, http.StatusCreated, res.Status, res.Raw)
	var appt struct {
		ID string `json:"id"`
	}
	res.into(t, &appt)

	res = do(t, http.MethodGet, "/api/v1/appointments/"+appt.ID, pemilik.AccessToken, nil)
	assert.Equal(t, http.StatusOK, res.Status)

	res = do(t, http.MethodGet, "/api/v1/appointments/"+appt.ID, orangLain.AccessToken, nil)
	assert.Equal(t, http.StatusForbidden, res.Status, res.Raw)

	// Admin tetap boleh.
	res = do(t, http.MethodGet, "/api/v1/appointments/"+appt.ID, admin.AccessToken, nil)
	assert.Equal(t, http.StatusOK, res.Status)
}

func TestBookingIdempotencyLewatHeaderDanBody(t *testing.T) {
	admin := login(t, "admin@demo.id", demoPassword)
	doctorID, _ := createDoctor(t, admin.AccessToken, "idem")
	scheduleID := createSchedule(t, admin.AccessToken, doctorID, "16:45", "17:45", 5)
	_, pasien := registerPatient(t, "idem")

	body := map[string]any{
		"scheduleId": scheduleID, "date": todayISO(), "idempotencyKey": "kunci-tetap-1",
	}

	first := do(t, http.MethodPost, "/api/v1/appointments", pasien.AccessToken, body)
	require.Equal(t, http.StatusCreated, first.Status, first.Raw)
	second := do(t, http.MethodPost, "/api/v1/appointments", pasien.AccessToken, body)
	require.Equal(t, http.StatusCreated, second.Status, second.Raw)

	var a, b struct {
		ID      string `json:"id"`
		QueueNo int    `json:"queueNo"`
	}
	first.into(t, &a)
	second.into(t, &b)
	assert.Equal(t, a.ID, b.ID, "request ulang dengan kunci sama mengembalikan booking yang sama")
	assert.Equal(t, a.QueueNo, b.QueueNo)

	// Tanpa kunci idempotency, booking kedua di slot yang sama ditolak sebagai duplikat.
	res := do(t, http.MethodPost, "/api/v1/appointments", pasien.AccessToken, map[string]any{
		"scheduleId": scheduleID, "date": todayISO(),
	})
	assert.Equal(t, http.StatusConflict, res.Status, res.Raw)
	assert.Equal(t, httpx.CodeDuplicateBooking, res.code())
}

// TestBookingSerentakKuotaSatu adalah inti dari penguncian baris jadwal:
// sepuluh pasien menekan tombol booking bersamaan pada slot berkuota 1,
// dan hanya satu yang boleh berhasil.
func TestBookingSerentakKuotaSatu(t *testing.T) {
	admin := login(t, "admin@demo.id", demoPassword)
	doctorID, _ := createDoctor(t, admin.AccessToken, "rebutan")
	scheduleID := createSchedule(t, admin.AccessToken, doctorID, "18:00", "19:00", 1)

	const peserta = 10
	tokens := make([]string, 0, peserta)
	for i := 0; i < peserta; i++ {
		_, pair := registerPatient(t, fmt.Sprintf("rebutan-%d", i))
		tokens = append(tokens, pair.AccessToken)
	}

	type outcome struct {
		status int
		code   string
	}
	results := make([]outcome, peserta)
	var start sync.WaitGroup
	var done sync.WaitGroup
	start.Add(1)
	for i := 0; i < peserta; i++ {
		done.Add(1)
		go func(idx int) {
			defer done.Done()
			start.Wait() // semua goroutine menembak sedekat mungkin
			res := send(http.MethodPost, "/api/v1/appointments", tokens[idx], map[string]any{
				"scheduleId": scheduleID, "date": todayISO(),
			})
			results[idx] = outcome{status: res.Status, code: res.code()}
		}(i)
	}
	start.Done()
	done.Wait()

	sukses, penuh := 0, 0
	for i, r := range results {
		switch r.status {
		case http.StatusCreated:
			sukses++
		case http.StatusConflict:
			assert.Equal(t, httpx.CodeQuotaFull, r.code, "peserta %d", i)
			penuh++
		default:
			t.Fatalf("peserta %d mendapat status tak terduga: %d (%s)", i, r.status, r.code)
		}
	}
	assert.Equal(t, 1, sukses, "kuota 1 berarti tepat satu pasien berhasil")
	assert.Equal(t, peserta-1, penuh, "sisanya harus ditolak dengan QUOTA_FULL")

	// Papan antrian membuktikan hanya ada satu nomor.
	res := do(t, http.MethodGet, "/api/v1/schedules/"+scheduleID+"/queue", admin.AccessToken, nil)
	var board struct {
		Waiting []int `json:"waiting"`
		Total   int   `json:"total"`
	}
	res.into(t, &board)
	assert.Equal(t, 1, board.Total)
	assert.Equal(t, []int{1}, board.Waiting)
}

// TestNomorAntrianBerurutan memeriksa bahwa nomor antrian naik satu per satu
// walau booking datang bersamaan (unique index + MAX(queue_no) di dalam transaksi).
func TestNomorAntrianBerurutan(t *testing.T) {
	admin := login(t, "admin@demo.id", demoPassword)
	doctorID, _ := createDoctor(t, admin.AccessToken, "urut")
	scheduleID := createSchedule(t, admin.AccessToken, doctorID, "19:15", "20:15", 8)

	const peserta = 8
	tokens := make([]string, 0, peserta)
	for i := 0; i < peserta; i++ {
		_, pair := registerPatient(t, fmt.Sprintf("urut-%d", i))
		tokens = append(tokens, pair.AccessToken)
	}

	// Hasil dikumpulkan dulu; assert dijalankan di goroutine test utama.
	responses := make([]result, peserta)
	var start, done sync.WaitGroup
	start.Add(1)
	for i := 0; i < peserta; i++ {
		done.Add(1)
		go func(idx int) {
			defer done.Done()
			start.Wait()
			responses[idx] = send(http.MethodPost, "/api/v1/appointments", tokens[idx], map[string]any{
				"scheduleId": scheduleID, "date": todayISO(),
			})
		}(i)
	}
	start.Done()
	done.Wait()

	seen := map[int]bool{}
	for i, res := range responses {
		require.Equal(t, http.StatusCreated, res.Status, "peserta %d: %s", i, res.Raw)
		var appt struct {
			QueueNo int `json:"queueNo"`
		}
		res.into(t, &appt)
		assert.False(t, seen[appt.QueueNo], "nomor %d terbit dua kali", appt.QueueNo)
		seen[appt.QueueNo] = true
		assert.GreaterOrEqual(t, appt.QueueNo, 1)
		assert.LessOrEqual(t, appt.QueueNo, peserta)
	}
	assert.Len(t, seen, peserta, "nomor 1..8 terbit tepat sekali")
}

func TestBookingDitolakSaatHariTidakSesuai(t *testing.T) {
	admin := login(t, "admin@demo.id", demoPassword)
	doctorID, _ := createDoctor(t, admin.AccessToken, "harisalah")

	// Jadwal untuk besok, tapi dibooking untuk hari ini.
	besok := isoWeekdayToday()%7 + 1
	res := do(t, http.MethodPost, "/api/v1/admin/schedules", admin.AccessToken, map[string]any{
		"doctorId": doctorID, "dayOfWeek": besok,
		"startTime": "20:30", "endTime": "21:30", "quota": 3,
	})
	require.Equal(t, http.StatusCreated, res.Status, res.Raw)
	var schedule struct {
		ID string `json:"id"`
	}
	res.into(t, &schedule)

	_, pasien := registerPatient(t, "harisalah")
	res = do(t, http.MethodPost, "/api/v1/appointments", pasien.AccessToken, map[string]any{
		"scheduleId": schedule.ID, "date": todayISO(),
	})
	require.Equal(t, http.StatusUnprocessableEntity, res.Status, res.Raw)
	assert.Equal(t, httpx.CodeScheduleMismatch, res.code())
}

func TestBookingTanggalLewat(t *testing.T) {
	admin := login(t, "admin@demo.id", demoPassword)
	doctorID, _ := createDoctor(t, admin.AccessToken, "lewat")
	scheduleID := createSchedule(t, admin.AccessToken, doctorID, "21:45", "22:45", 3)
	_, pasien := registerPatient(t, "lewat")

	res := do(t, http.MethodPost, "/api/v1/appointments", pasien.AccessToken, map[string]any{
		"scheduleId": scheduleID, "date": "2020-01-01",
	})
	require.Equal(t, http.StatusUnprocessableEntity, res.Status, res.Raw)
	assert.Equal(t, httpx.CodeDateInPast, res.code())
}

func TestCancelOlehPasien(t *testing.T) {
	admin := login(t, "admin@demo.id", demoPassword)
	doctorID, _ := createDoctor(t, admin.AccessToken, "batal")
	scheduleID := createSchedule(t, admin.AccessToken, doctorID, "22:50", "23:30", 2)
	_, pasien := registerPatient(t, "batal")

	res := do(t, http.MethodPost, "/api/v1/appointments", pasien.AccessToken, map[string]any{
		"scheduleId": scheduleID, "date": todayISO(),
	})
	require.Equal(t, http.StatusCreated, res.Status, res.Raw)
	var appt struct {
		ID   string `json:"id"`
		Code string `json:"code"`
	}
	res.into(t, &appt)

	res = do(t, http.MethodPatch, "/api/v1/appointments/"+appt.ID+"/cancel", pasien.AccessToken, nil)
	require.Equal(t, http.StatusOK, res.Status, res.Raw)
	var cancelled struct {
		Status string `json:"status"`
	}
	res.into(t, &cancelled)
	assert.Equal(t, "CANCELLED", cancelled.Status)

	// Setelah dibatalkan, booking baru di slot yang sama kembali diizinkan
	// dan mendapat nomor berikutnya (nomor lama tidak dipakai ulang).
	res = do(t, http.MethodPost, "/api/v1/appointments", pasien.AccessToken, map[string]any{
		"scheduleId": scheduleID, "date": todayISO(),
	})
	require.Equal(t, http.StatusCreated, res.Status, res.Raw)
	var ulang struct {
		QueueNo int `json:"queueNo"`
	}
	res.into(t, &ulang)
	assert.Equal(t, 2, ulang.QueueNo)

	// Check-in booking yang sudah dibatalkan ditolak.
	res = do(t, http.MethodPost, "/api/v1/admin/check-in", admin.AccessToken,
		map[string]string{"code": appt.Code})
	assert.Equal(t, http.StatusConflict, res.Status, res.Raw)
}

func TestJadwalBentrokDitolak(t *testing.T) {
	admin := login(t, "admin@demo.id", demoPassword)
	doctorID, _ := createDoctor(t, admin.AccessToken, "bentrok")
	createSchedule(t, admin.AccessToken, doctorID, "08:00", "10:00", 5)

	res := do(t, http.MethodPost, "/api/v1/admin/schedules", admin.AccessToken, map[string]any{
		"doctorId": doctorID, "dayOfWeek": isoWeekdayToday(),
		"startTime": "09:00", "endTime": "11:00", "quota": 5,
	})
	require.Equal(t, http.StatusConflict, res.Status, res.Raw)
	assert.Equal(t, httpx.CodeConflict, res.code())

	// Jam yang tidak bertabrakan tetap diterima.
	res = do(t, http.MethodPost, "/api/v1/admin/schedules", admin.AccessToken, map[string]any{
		"doctorId": doctorID, "dayOfWeek": isoWeekdayToday(),
		"startTime": "10:00", "endTime": "11:00", "quota": 5,
	})
	assert.Equal(t, http.StatusCreated, res.Status, res.Raw)
}

func TestJamMulaiHarusSebelumJamSelesai(t *testing.T) {
	admin := login(t, "admin@demo.id", demoPassword)
	doctorID, _ := createDoctor(t, admin.AccessToken, "jamkacau")

	res := do(t, http.MethodPost, "/api/v1/admin/schedules", admin.AccessToken, map[string]any{
		"doctorId": doctorID, "dayOfWeek": isoWeekdayToday(),
		"startTime": "12:00", "endTime": "11:00", "quota": 5,
	})
	assert.Equal(t, http.StatusBadRequest, res.Status, res.Raw)
	assert.Equal(t, httpx.CodeValidation, res.code())
}

func TestDeaktivasiDokterMenutupBooking(t *testing.T) {
	admin := login(t, "admin@demo.id", demoPassword)
	doctorID, _ := createDoctor(t, admin.AccessToken, "nonaktif")
	scheduleID := createSchedule(t, admin.AccessToken, doctorID, "07:00", "07:45", 5)
	_, pasien := registerPatient(t, "nonaktif")

	res := do(t, http.MethodDelete, "/api/v1/admin/doctors/"+doctorID, admin.AccessToken, nil)
	require.Equal(t, http.StatusNoContent, res.Status, res.Raw)

	res = do(t, http.MethodPost, "/api/v1/appointments", pasien.AccessToken, map[string]any{
		"scheduleId": scheduleID, "date": todayISO(),
	})
	require.Equal(t, http.StatusConflict, res.Status, res.Raw)
	assert.Equal(t, httpx.CodeConflict, res.code())
}

func TestEndpointTidakDikenalDanUUIDSalah(t *testing.T) {
	_, pasien := registerPatient(t, "404")

	res := do(t, http.MethodGet, "/api/v1/tidak-ada", pasien.AccessToken, nil)
	assert.Equal(t, http.StatusNotFound, res.Status)

	res = do(t, http.MethodGet, "/api/v1/appointments/bukan-uuid", pasien.AccessToken, nil)
	assert.Equal(t, http.StatusBadRequest, res.Status, res.Raw)
	assert.Equal(t, httpx.CodeValidation, res.code())

	res = do(t, http.MethodPost, "/api/v1/auth/login", "", "bukan json")
	assert.Equal(t, http.StatusBadRequest, res.Status)
}

func TestUpdateProfilPasien(t *testing.T) {
	_, pasien := registerPatient(t, "profil")

	res := do(t, http.MethodPut, "/api/v1/me", pasien.AccessToken, map[string]string{
		"name": "Budi Baru", "phone": "081299998888", "address": "Jl. Baru No. 9",
	})
	require.Equal(t, http.StatusOK, res.Status, res.Raw)

	res = do(t, http.MethodGet, "/api/v1/me", pasien.AccessToken, nil)
	var me struct {
		Name    string `json:"name"`
		Phone   string `json:"phone"`
		Address string `json:"address"`
	}
	res.into(t, &me)
	assert.Equal(t, "Budi Baru", me.Name)
	assert.Equal(t, "081299998888", me.Phone)
	assert.Equal(t, "Jl. Baru No. 9", me.Address)
}
