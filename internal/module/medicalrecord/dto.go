package medicalrecord

import "github.com/google/uuid"

type CreateRecordRequest struct {
	Anamnesis string `json:"anamnesis" validate:"omitempty,max=2000"`
	Diagnosis string `json:"diagnosis" validate:"required,max=255"`
	ICD10Code string `json:"icd10Code" validate:"omitempty,max=10"`
	Notes     string `json:"notes" validate:"omitempty,max=2000"`
}

type PrescriptionItemRequest struct {
	MedicineID   uuid.UUID `json:"medicineId" validate:"required"`
	Dosage       string    `json:"dosage" validate:"required,max=100"`
	Quantity     int       `json:"quantity" validate:"required,min=1,max=1000"`
	Instructions string    `json:"instructions" validate:"omitempty,max=255"`
}

type CreatePrescriptionRequest struct {
	Notes string                    `json:"notes" validate:"omitempty,max=500"`
	Items []PrescriptionItemRequest `json:"items" validate:"required,min=1,max=20,dive"`
}

type MedicineSummary struct {
	ID   uuid.UUID `json:"id"`
	Code string    `json:"code"`
	Name string    `json:"name"`
	Unit string    `json:"unit"`
}

type ItemResponse struct {
	ID           uuid.UUID        `json:"id"`
	Medicine     *MedicineSummary `json:"medicine,omitempty"`
	Dosage       string           `json:"dosage"`
	Quantity     int              `json:"quantity"`
	Instructions *string          `json:"instructions"`
}

type PrescriptionResponse struct {
	ID    uuid.UUID      `json:"id"`
	Notes *string        `json:"notes"`
	Items []ItemResponse `json:"items"`
}

type RecordResponse struct {
	ID            uuid.UUID             `json:"id"`
	AppointmentID uuid.UUID             `json:"appointmentId"`
	Anamnesis     *string               `json:"anamnesis"`
	Diagnosis     string                `json:"diagnosis"`
	ICD10Code     *string               `json:"icd10Code"`
	Notes         *string               `json:"notes"`
	Prescription  *PrescriptionResponse `json:"prescription,omitempty"`
}

func NewRecordResponse(r MedicalRecord) RecordResponse {
	res := RecordResponse{
		ID: r.ID, AppointmentID: r.AppointmentID, Anamnesis: r.Anamnesis,
		Diagnosis: r.Diagnosis, ICD10Code: r.ICD10Code, Notes: r.Notes,
	}
	if r.Prescription != nil {
		p := NewPrescriptionResponse(*r.Prescription)
		res.Prescription = &p
	}
	return res
}

func NewPrescriptionResponse(p Prescription) PrescriptionResponse {
	res := PrescriptionResponse{ID: p.ID, Notes: p.Notes, Items: make([]ItemResponse, 0, len(p.Items))}
	for _, item := range p.Items {
		it := ItemResponse{ID: item.ID, Dosage: item.Dosage, Quantity: item.Quantity, Instructions: item.Instructions}
		if item.Medicine != nil {
			it.Medicine = &MedicineSummary{ID: item.Medicine.ID, Code: item.Medicine.Code, Name: item.Medicine.Name, Unit: item.Medicine.Unit}
		}
		res.Items = append(res.Items, it)
	}
	return res
}
