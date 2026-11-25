package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// ClockTime adalah jam dinding tanpa tanggal, untuk kolom TIME (jam praktik dokter).
// Dibuat tipe sendiri supaya JSON selalu "HH:mm" dan tidak ikut terpengaruh zona waktu,
// berbeda dengan time.Time yang membawa tanggal dan offset.
type ClockTime struct {
	Hour   int
	Minute int
}

func ParseClock(s string) (ClockTime, error) {
	s = strings.TrimSpace(s)
	if len(s) > 5 {
		s = s[:5] // "08:00:00" dari Postgres -> "08:00"
	}
	t, err := time.Parse("15:04", s)
	if err != nil {
		return ClockTime{}, fmt.Errorf("jam %q harus format HH:mm", s)
	}
	return ClockTime{Hour: t.Hour(), Minute: t.Minute()}, nil
}

func MustParseClock(s string) ClockTime {
	c, err := ParseClock(s)
	if err != nil {
		panic(err)
	}
	return c
}

func (c ClockTime) String() string { return fmt.Sprintf("%02d:%02d", c.Hour, c.Minute) }

func (c ClockTime) Minutes() int { return c.Hour*60 + c.Minute }

func (c ClockTime) Before(other ClockTime) bool { return c.Minutes() < other.Minutes() }

func (c ClockTime) Value() (driver.Value, error) { return c.String() + ":00", nil }

func (c *ClockTime) Scan(value any) error {
	switch v := value.(type) {
	case nil:
		*c = ClockTime{}
		return nil
	case string:
		parsed, err := ParseClock(v)
		if err != nil {
			return err
		}
		*c = parsed
		return nil
	case []byte:
		parsed, err := ParseClock(string(v))
		if err != nil {
			return err
		}
		*c = parsed
		return nil
	case time.Time:
		*c = ClockTime{Hour: v.Hour(), Minute: v.Minute()}
		return nil
	default:
		return fmt.Errorf("tidak bisa membaca %T sebagai jam", value)
	}
}

func (c ClockTime) MarshalJSON() ([]byte, error) { return json.Marshal(c.String()) }

func (c *ClockTime) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	parsed, err := ParseClock(s)
	if err != nil {
		return err
	}
	*c = parsed
	return nil
}

// GormDataType memastikan GORM membuat kolom TIME untuk tipe ini.
func (ClockTime) GormDataType() string { return "time" }

const DateLayout = "2006-01-02"

// ParseDate membaca "yyyy-MM-dd" sebagai tanggal polos (UTC tengah malam).
func ParseDate(s string) (time.Time, error) {
	t, err := time.ParseInLocation(DateLayout, strings.TrimSpace(s), time.UTC)
	if err != nil {
		return time.Time{}, fmt.Errorf("tanggal %q harus format yyyy-MM-dd", s)
	}
	return t, nil
}

// FormatDate dipakai DTO supaya tanggal selalu keluar sebagai "yyyy-MM-dd".
func FormatDate(t time.Time) string { return t.Format(DateLayout) }
