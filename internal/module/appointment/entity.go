// Package appointment mengatur booking, nomor antrian, dan status kunjungan pasien.
package appointment

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/aulansah/medikita-api/internal/model"
	"github.com/aulansah/medikita-api/internal/module/master"
	"github.com/aulansah/medikita-api/internal/module/patient"
)

type Status string

const (
	StatusBooked     Status = "BOOKED"
	StatusCheckedIn  Status = "CHECKED_IN"
	StatusInProgress Status = "IN_PROGRESS"
	StatusDone       Status = "DONE"
	StatusCancelled  Status = "CANCELLED"
)

// transitions adalah state machine kunjungan. Ditulis sebagai data, bukan rangkaian if,
// supaya aturannya mudah dibaca dan dites.
var transitions = map[Status][]Status{
	StatusBooked:     {StatusCheckedIn, StatusCancelled},
	StatusCheckedIn:  {StatusInProgress, StatusCancelled},
	StatusInProgress: {StatusDone},
	StatusDone:       {},
	StatusCancelled:  {},
}

func (s Status) Valid() bool {
	_, ok := transitions[s]
	return ok
}

func (s Status) CanMoveTo(next Status) bool {
	for _, allowed := range transitions[s] {
		if allowed == next {
			return true
		}
	}
	return false
}

// IsActive menandai booking yang masih memakai kuota dan nomor antrian.
func (s Status) IsActive() bool { return s != StatusCancelled }

// IsWaiting menandai pasien yang masih menunggu dipanggil.
func (s Status) IsWaiting() bool { return s == StatusBooked || s == StatusCheckedIn }

var statusLabels = map[Status]string{
	StatusBooked:     "Terdaftar",
	StatusCheckedIn:  "Sudah check-in",
	StatusInProgress: "Sedang diperiksa",
	StatusDone:       "Selesai",
	StatusCancelled:  "Dibatalkan",
}

func (s Status) Label() string { return statusLabels[s] }

type Appointment struct {
	model.Base
	Code            string           `gorm:"size:40;not null" json:"code"`
	PatientID       uuid.UUID        `gorm:"type:uuid;not null" json:"-"`
	ScheduleID      uuid.UUID        `gorm:"type:uuid;not null" json:"-"`
	AppointmentDate time.Time        `gorm:"type:date;not null" json:"-"`
	QueueNo         int              `gorm:"not null" json:"queueNo"`
	Status          Status           `gorm:"size:20;not null;default:BOOKED" json:"status"`
	Complaint       *string          `json:"complaint"`
	IdempotencyKey  *string          `gorm:"size:80" json:"-"`
	Patient         *patient.Patient `gorm:"foreignKey:PatientID" json:"-"`
	Schedule        *master.Schedule `gorm:"foreignKey:ScheduleID" json:"-"`
}

func (Appointment) TableName() string { return "appointments" }

// BuildCode membentuk kode booking yang dicetak di tiket dan dipindai di kiosk,
// contoh: MDK-20261125-3F2A-007. Potongan UUID jadwal membuat kode unik antar poli
// tanpa membocorkan id penuh.
func BuildCode(date time.Time, scheduleID uuid.UUID, queueNo int) string {
	short := strings.ToUpper(scheduleID.String()[:4])
	return fmt.Sprintf("MDK-%s-%s-%03d", date.Format("20060102"), short, queueNo)
}

// MoveTo memindahkan status dengan menjaga aturan state machine.
func (a *Appointment) MoveTo(next Status) error {
	if !next.Valid() {
		return fmt.Errorf("status %q tidak dikenal", next)
	}
	if a.Status == next {
		return fmt.Errorf("kunjungan sudah berstatus %s", next.Label())
	}
	if !a.Status.CanMoveTo(next) {
		return fmt.Errorf("status %s tidak bisa langsung menjadi %s", a.Status.Label(), next.Label())
	}
	a.Status = next
	return nil
}

func (a Appointment) DateString() string { return model.FormatDate(a.AppointmentDate) }

// IsOn membandingkan tanggal kunjungan dengan tanggal lain tanpa ikut membandingkan jam.
func (a Appointment) IsOn(date time.Time) bool {
	return a.AppointmentDate.Year() == date.Year() &&
		a.AppointmentDate.Month() == date.Month() &&
		a.AppointmentDate.Day() == date.Day()
}
