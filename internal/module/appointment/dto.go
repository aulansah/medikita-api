package appointment

import (
	"github.com/google/uuid"

	"github.com/aulansah/medikita-api/internal/model"
)

type CreateRequest struct {
	ScheduleID     uuid.UUID `json:"scheduleId" validate:"required"`
	Date           string    `json:"date" validate:"required,isodate"`
	Complaint      string    `json:"complaint" validate:"omitempty,max=500"`
	IdempotencyKey string    `json:"idempotencyKey" validate:"omitempty,max=80"`
}

type UpdateStatusRequest struct {
	Status Status `json:"status" validate:"required,oneof=CHECKED_IN IN_PROGRESS DONE"`
}

type CheckInRequest struct {
	Code string `json:"code" validate:"required,max=40"`
}

type PatientSummary struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type DoctorSummary struct {
	ID             uuid.UUID `json:"id"`
	Name           string    `json:"name"`
	PolyclinicName string    `json:"polyclinicName"`
}

type ScheduleSummary struct {
	ID        uuid.UUID       `json:"id"`
	StartTime model.ClockTime `json:"startTime"`
	EndTime   model.ClockTime `json:"endTime"`
}

type Response struct {
	ID          uuid.UUID        `json:"id"`
	Code        string           `json:"code"`
	Date        string           `json:"date"`
	QueueNo     int              `json:"queueNo"`
	Status      Status           `json:"status"`
	StatusLabel string           `json:"statusLabel"`
	Complaint   *string          `json:"complaint"`
	Patient     *PatientSummary  `json:"patient,omitempty"`
	Doctor      *DoctorSummary   `json:"doctor,omitempty"`
	Schedule    *ScheduleSummary `json:"schedule,omitempty"`
	CreatedAt   string           `json:"createdAt"`
}

func NewResponse(a Appointment) Response {
	res := Response{
		ID: a.ID, Code: a.Code, Date: a.DateString(), QueueNo: a.QueueNo,
		Status: a.Status, StatusLabel: a.Status.Label(), Complaint: a.Complaint,
		CreatedAt: a.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
	if a.Patient != nil {
		res.Patient = &PatientSummary{ID: a.Patient.ID, Name: a.Patient.Name}
	}
	if a.Schedule != nil {
		res.Schedule = &ScheduleSummary{ID: a.Schedule.ID, StartTime: a.Schedule.StartTime, EndTime: a.Schedule.EndTime}
		if a.Schedule.Doctor != nil {
			doctor := DoctorSummary{ID: a.Schedule.Doctor.ID, Name: a.Schedule.Doctor.Name}
			if a.Schedule.Doctor.Polyclinic != nil {
				doctor.PolyclinicName = a.Schedule.Doctor.Polyclinic.Name
			}
			res.Doctor = &doctor
		}
	}
	return res
}

func NewResponses(items []Appointment) []Response {
	res := make([]Response, 0, len(items))
	for _, a := range items {
		res = append(res, NewResponse(a))
	}
	return res
}

// QueueBoardResponse adalah papan antrian satu slot praktik: dipakai layar ruang tunggu
// dan app pasien untuk tahu "sekarang nomor berapa".
type QueueBoardResponse struct {
	ScheduleID uuid.UUID `json:"scheduleId"`
	Date       string    `json:"date"`
	NowServing int       `json:"nowServing"`
	Waiting    []int     `json:"waiting"`
	Done       int       `json:"done"`
	Total      int       `json:"total"`
}
