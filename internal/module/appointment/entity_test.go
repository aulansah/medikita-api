package appointment

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStatusTransitions(t *testing.T) {
	cases := []struct {
		name    string
		from    Status
		to      Status
		wantErr string
	}{
		{"booked ke check-in", StatusBooked, StatusCheckedIn, ""},
		{"booked ke batal", StatusBooked, StatusCancelled, ""},
		{"check-in ke diperiksa", StatusCheckedIn, StatusInProgress, ""},
		{"diperiksa ke selesai", StatusInProgress, StatusDone, ""},
		{"booked langsung selesai ditolak", StatusBooked, StatusDone,
			"status Terdaftar tidak bisa langsung menjadi Selesai"},
		{"booked langsung diperiksa ditolak", StatusBooked, StatusInProgress,
			"status Terdaftar tidak bisa langsung menjadi Sedang diperiksa"},
		{"selesai tidak bisa dibatalkan", StatusDone, StatusCancelled,
			"status Selesai tidak bisa langsung menjadi Dibatalkan"},
		{"batal tidak bisa dihidupkan lagi", StatusCancelled, StatusCheckedIn,
			"status Dibatalkan tidak bisa langsung menjadi Sudah check-in"},
		{"status yang sama ditolak", StatusCheckedIn, StatusCheckedIn,
			"kunjungan sudah berstatus Sudah check-in"},
		{"status tak dikenal ditolak", StatusBooked, Status("SELESAI_BANGET"),
			`status "SELESAI_BANGET" tidak dikenal`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := &Appointment{Status: tc.from}
			err := a.MoveTo(tc.to)
			if tc.wantErr == "" {
				require.NoError(t, err)
				assert.Equal(t, tc.to, a.Status, "status harus berpindah")
				return
			}
			require.Error(t, err)
			assert.EqualError(t, err, tc.wantErr)
			assert.Equal(t, tc.from, a.Status, "status tidak boleh berubah saat transisi ditolak")
		})
	}
}

func TestStatusFlags(t *testing.T) {
	assert.True(t, StatusBooked.IsActive(), "booking yang belum dibatalkan tetap memakai kuota")
	assert.True(t, StatusDone.IsActive(), "kunjungan selesai tetap memakai kuota hari itu")
	assert.False(t, StatusCancelled.IsActive())

	assert.True(t, StatusBooked.IsWaiting())
	assert.True(t, StatusCheckedIn.IsWaiting())
	assert.False(t, StatusInProgress.IsWaiting())
	assert.False(t, StatusDone.IsWaiting())

	assert.True(t, StatusBooked.Valid())
	assert.False(t, Status("APA_AJA").Valid())
}

func TestBuildCode(t *testing.T) {
	scheduleID := uuid.MustParse("3f2a9c4e-1111-2222-3333-444455556666")
	code := BuildCode(dateOf(2026, time.November, 25), scheduleID, 7)
	assert.Equal(t, "MDK-20261125-3F2A-007", code)

	// Nomor antrian tiga digit tetap utuh, tidak terpotong.
	assert.Equal(t, "MDK-20261125-3F2A-123", BuildCode(dateOf(2026, time.November, 25), scheduleID, 123))

	// Jadwal berbeda menghasilkan kode berbeda walau tanggal dan nomornya sama.
	other := uuid.MustParse("aaaa1111-1111-2222-3333-444455556666")
	assert.NotEqual(t, code, BuildCode(dateOf(2026, time.November, 25), other, 7))
}

func TestIsOnMengabaikanJam(t *testing.T) {
	a := Appointment{AppointmentDate: time.Date(2026, 11, 25, 17, 0, 0, 0, time.UTC)}
	assert.True(t, a.IsOn(dateOf(2026, time.November, 25)))
	assert.False(t, a.IsOn(dateOf(2026, time.November, 26)))
	assert.False(t, a.IsOn(dateOf(2025, time.November, 25)))
}

func TestDateString(t *testing.T) {
	a := Appointment{AppointmentDate: dateOf(2026, time.December, 1)}
	assert.Equal(t, "2026-12-01", a.DateString())
}
