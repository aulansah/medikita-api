package httpx

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAppErrorHTTPStatus(t *testing.T) {
	cases := map[string]int{
		CodeValidation:              http.StatusBadRequest,
		CodeUnauthorized:            http.StatusUnauthorized,
		CodeForbidden:               http.StatusForbidden,
		CodeNotFound:                http.StatusNotFound,
		CodeConflict:                http.StatusConflict,
		CodeQuotaFull:               http.StatusConflict,
		CodeDuplicateBooking:        http.StatusConflict,
		CodeInvalidStatus:           http.StatusConflict,
		CodeScheduleMismatch:        http.StatusUnprocessableEntity,
		CodeDateInPast:              http.StatusUnprocessableEntity,
		CodeTooManyRequests:         http.StatusTooManyRequests,
		CodeInternal:                http.StatusInternalServerError,
		"KODE_BARU_BELUM_DIPETAKAN": http.StatusInternalServerError,
	}
	for code, want := range cases {
		assert.Equal(t, want, New(code, "pesan").HTTPStatus(), "kode %s", code)
	}
}

func TestAppErrorAsDanUnwrap(t *testing.T) {
	cause := errors.New("koneksi database putus")
	err := Wrap(CodeInternal, "Gagal menyimpan", cause)

	appErr, ok := As(err)
	require.True(t, ok)
	assert.Equal(t, CodeInternal, appErr.Code)
	assert.ErrorIs(t, err, cause, "error asli tetap bisa ditelusuri")
	assert.Contains(t, err.Error(), "koneksi database putus")

	_, ok = As(errors.New("error biasa"))
	assert.False(t, ok, "error biasa tidak boleh dianggap AppError")

	// Dibungkus fmt.Errorf pun masih terdeteksi.
	wrapped := errors.Join(errors.New("lapisan luar"), New(CodeNotFound, "x"))
	appErr, ok = As(wrapped)
	require.True(t, ok)
	assert.Equal(t, CodeNotFound, appErr.Code)
}

func TestNotFoundDanForbidden(t *testing.T) {
	assert.Equal(t, "Jadwal tidak ditemukan", NotFound("Jadwal").Message)
	assert.Equal(t, CodeForbidden, Forbidden().Code)
}

func TestPageOffset(t *testing.T) {
	assert.Equal(t, 0, Page{Number: 1, Size: 20}.Offset())
	assert.Equal(t, 20, Page{Number: 2, Size: 20}.Offset())
	assert.Equal(t, 90, Page{Number: 10, Size: 10}.Offset())
}

func TestNewMeta(t *testing.T) {
	meta := NewMeta(Page{Number: 2, Size: 20}, 45)
	assert.Equal(t, 2, meta.Page)
	assert.Equal(t, 20, meta.Size)
	assert.Equal(t, int64(45), meta.TotalItems)
	assert.Equal(t, 3, meta.TotalPages, "45 baris dengan ukuran 20 menjadi 3 halaman")

	assert.Equal(t, 0, NewMeta(Page{Number: 1, Size: 20}, 0).TotalPages)
	assert.Equal(t, 1, NewMeta(Page{Number: 1, Size: 20}, 20).TotalPages, "pas satu halaman")
	assert.Equal(t, 2, NewMeta(Page{Number: 1, Size: 20}, 21).TotalPages)
}

type sampleRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=8"`
	NIK      string `json:"nik" validate:"required,len=16,numeric"`
	Date     string `json:"date" validate:"required,isodate"`
	Start    string `json:"startTime" validate:"required,hhmm"`
	Gender   string `json:"gender" validate:"required,oneof=MALE FEMALE"`
}

func validRequest() sampleRequest {
	return sampleRequest{
		Email: "pasien@demo.id", Password: "Demo12345!", NIK: "3201010101010001",
		Date: "2026-11-25", Start: "08:00", Gender: "MALE",
	}
}

func TestValidateSukses(t *testing.T) {
	require.NoError(t, Validate(validRequest()))
}

func TestValidatePesanIndonesiaDanNamaFieldJSON(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*sampleRequest)
		field   string
		message string
	}{
		{"email kosong", func(r *sampleRequest) { r.Email = "" }, "email", "email wajib diisi"},
		{"email salah format", func(r *sampleRequest) { r.Email = "pasien" }, "email", "Format email tidak valid"},
		{"password pendek", func(r *sampleRequest) { r.Password = "123" }, "password", "password minimal 8"},
		{"nik bukan 16 digit", func(r *sampleRequest) { r.NIK = "320101" }, "nik", "nik harus 16 karakter"},
		{"nik bukan angka", func(r *sampleRequest) { r.NIK = "32010101010100AB" }, "nik", "nik hanya boleh angka"},
		{"tanggal salah format", func(r *sampleRequest) { r.Date = "25-11-2026" }, "date", "date harus format tanggal yyyy-MM-dd"},
		{"jam salah format", func(r *sampleRequest) { r.Start = "8 pagi" }, "startTime", "startTime harus format jam HH:mm"},
		{"gender di luar daftar", func(r *sampleRequest) { r.Gender = "X" }, "gender", "gender harus salah satu dari: MALE FEMALE"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := validRequest()
			tc.mutate(&req)

			err := Validate(req)
			appErr, ok := As(err)
			require.True(t, ok, "harus AppError: %v", err)
			assert.Equal(t, CodeValidation, appErr.Code)
			require.Len(t, appErr.Fields, 1)
			assert.Equal(t, tc.field, appErr.Fields[0].Field,
				"pesan memakai nama field JSON, bukan nama field Go")
			assert.Equal(t, tc.message, appErr.Fields[0].Message)
		})
	}
}

func TestValidateMengumpulkanSemuaKesalahan(t *testing.T) {
	err := Validate(sampleRequest{})
	appErr, ok := As(err)
	require.True(t, ok)
	assert.Len(t, appErr.Fields, 6, "semua field salah dilaporkan sekaligus, bukan satu per satu")
}
