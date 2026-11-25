package model

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseClock(t *testing.T) {
	c, err := ParseClock("08:30")
	require.NoError(t, err)
	assert.Equal(t, 8, c.Hour)
	assert.Equal(t, 30, c.Minute)
	assert.Equal(t, "08:30", c.String())

	// Postgres mengembalikan "08:00:00"; detik dibuang, bukan ditolak.
	c, err = ParseClock("08:00:00")
	require.NoError(t, err)
	assert.Equal(t, "08:00", c.String())

	c, err = ParseClock("  17:05  ")
	require.NoError(t, err)
	assert.Equal(t, "17:05", c.String())
}

func TestParseClockTidakValid(t *testing.T) {
	for _, in := range []string{"", "8:00 PM", "24:00", "12:60", "jam12", "1200"} {
		_, err := ParseClock(in)
		assert.Error(t, err, "jam %q harus ditolak", in)
	}
}

func TestClockMinutesDanBefore(t *testing.T) {
	pagi := MustParseClock("08:00")
	siang := MustParseClock("12:00")

	assert.Equal(t, 480, pagi.Minutes())
	assert.Equal(t, 720, siang.Minutes())
	assert.True(t, pagi.Before(siang))
	assert.False(t, siang.Before(pagi))
	assert.False(t, pagi.Before(pagi), "jam yang sama bukan 'sebelum'")
}

func TestClockJSON(t *testing.T) {
	type payload struct {
		Start ClockTime `json:"startTime"`
	}

	// Dikirim ke klien sebagai "HH:mm", bukan timestamp penuh.
	b, err := json.Marshal(payload{Start: MustParseClock("09:05")})
	require.NoError(t, err)
	assert.JSONEq(t, `{"startTime":"09:05"}`, string(b))

	var decoded payload
	require.NoError(t, json.Unmarshal([]byte(`{"startTime":"14:45"}`), &decoded))
	assert.Equal(t, "14:45", decoded.Start.String())

	err = json.Unmarshal([]byte(`{"startTime":"bukan jam"}`), &decoded)
	assert.Error(t, err)
}

func TestClockValueDanScan(t *testing.T) {
	// Ke database: disimpan dengan detik supaya cocok dengan kolom TIME.
	v, err := MustParseClock("07:15").Value()
	require.NoError(t, err)
	assert.Equal(t, "07:15:00", v)

	var c ClockTime
	require.NoError(t, c.Scan("07:15:00"))
	assert.Equal(t, "07:15", c.String())

	require.NoError(t, c.Scan([]byte("22:40:00")))
	assert.Equal(t, "22:40", c.String())

	require.NoError(t, c.Scan(nil))
	assert.Equal(t, "00:00", c.String())

	assert.Error(t, c.Scan(12345), "tipe yang tidak dikenal harus error, bukan diam-diam nol")
}

func TestParseDate(t *testing.T) {
	d, err := ParseDate("2026-11-25")
	require.NoError(t, err)
	assert.Equal(t, 2026, d.Year())
	assert.Equal(t, time.November, d.Month())
	assert.Equal(t, 25, d.Day())
	assert.Equal(t, time.UTC, d.Location(), "tanggal disimpan di UTC supaya tidak bergeser")
	assert.Equal(t, 0, d.Hour())

	for _, in := range []string{"", "25-11-2026", "2026/11/25", "2026-13-01", "2026-11-31"} {
		_, err := ParseDate(in)
		assert.Error(t, err, "tanggal %q harus ditolak", in)
	}
}

func TestFormatDate(t *testing.T) {
	d := time.Date(2026, 1, 9, 23, 59, 0, 0, time.UTC)
	assert.Equal(t, "2026-01-09", FormatDate(d))
	assert.Equal(t, "2026-01-09", FormatDate(d.Add(-time.Hour)), "jam tidak mengubah tanggal UTC")
}

func TestMustParseClockPanik(t *testing.T) {
	assert.Panics(t, func() { MustParseClock("99:99") })
}
