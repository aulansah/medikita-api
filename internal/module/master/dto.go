package master

import (
	"github.com/google/uuid"

	"github.com/aulansah/medikita-api/internal/model"
)

type PolyclinicResponse struct {
	ID          uuid.UUID `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
}

func NewPolyclinicResponse(p Polyclinic) PolyclinicResponse {
	return PolyclinicResponse{ID: p.ID, Code: p.Code, Name: p.Name, Description: p.Description}
}

type DoctorResponse struct {
	ID             uuid.UUID           `json:"id"`
	Name           string              `json:"name"`
	Specialization string              `json:"specialization"`
	STRNumber      *string             `json:"strNumber"`
	IsActive       bool                `json:"isActive"`
	Polyclinic     *PolyclinicResponse `json:"polyclinic,omitempty"`
}

func NewDoctorResponse(d Doctor) DoctorResponse {
	res := DoctorResponse{
		ID: d.ID, Name: d.Name, Specialization: d.Specialization,
		STRNumber: d.STRNumber, IsActive: d.IsActive,
	}
	if d.Polyclinic != nil {
		p := NewPolyclinicResponse(*d.Polyclinic)
		res.Polyclinic = &p
	}
	return res
}

type ScheduleResponse struct {
	ID        uuid.UUID       `json:"id"`
	DoctorID  uuid.UUID       `json:"doctorId"`
	DayOfWeek int             `json:"dayOfWeek"`
	DayName   string          `json:"dayName"`
	StartTime model.ClockTime `json:"startTime"`
	EndTime   model.ClockTime `json:"endTime"`
	Quota     int             `json:"quota"`
	IsActive  bool            `json:"isActive"`
}

func NewScheduleResponse(s Schedule) ScheduleResponse {
	return ScheduleResponse{
		ID: s.ID, DoctorID: s.DoctorID, DayOfWeek: s.DayOfWeek, DayName: DayName(s.DayOfWeek),
		StartTime: s.StartTime, EndTime: s.EndTime, Quota: s.Quota, IsActive: s.IsActive,
	}
}

// AvailabilityResponse adalah jadwal plus sisa kuota pada satu tanggal.
type AvailabilityResponse struct {
	ScheduleResponse
	Date           string `json:"date"`
	Booked         int    `json:"booked"`
	RemainingQuota int    `json:"remainingQuota"`
}

type MedicineResponse struct {
	ID    uuid.UUID `json:"id"`
	Code  string    `json:"code"`
	Name  string    `json:"name"`
	Unit  string    `json:"unit"`
	Stock int       `json:"stock"`
}

func NewMedicineResponse(m Medicine) MedicineResponse {
	return MedicineResponse{ID: m.ID, Code: m.Code, Name: m.Name, Unit: m.Unit, Stock: m.Stock}
}

type CreateDoctorRequest struct {
	Email          string    `json:"email" validate:"required,email,max=150"`
	Password       string    `json:"password" validate:"required,min=8,max=72"`
	Name           string    `json:"name" validate:"required,max=100"`
	Specialization string    `json:"specialization" validate:"required,max=100"`
	STRNumber      string    `json:"strNumber" validate:"omitempty,max=50"`
	PolyclinicID   uuid.UUID `json:"polyclinicId" validate:"required"`
}

type UpdateDoctorRequest struct {
	Name           string    `json:"name" validate:"required,max=100"`
	Specialization string    `json:"specialization" validate:"required,max=100"`
	STRNumber      string    `json:"strNumber" validate:"omitempty,max=50"`
	PolyclinicID   uuid.UUID `json:"polyclinicId" validate:"required"`
	IsActive       *bool     `json:"isActive"`
}

type ScheduleRequest struct {
	DoctorID  uuid.UUID `json:"doctorId" validate:"required"`
	DayOfWeek int       `json:"dayOfWeek" validate:"required,min=1,max=7"`
	StartTime string    `json:"startTime" validate:"required,hhmm"`
	EndTime   string    `json:"endTime" validate:"required,hhmm"`
	Quota     int       `json:"quota" validate:"required,min=1,max=200"`
	IsActive  *bool     `json:"isActive"`
}
