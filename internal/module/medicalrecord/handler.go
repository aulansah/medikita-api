package medicalrecord

import (
	"github.com/gofiber/fiber/v2"

	"github.com/aulansah/medikita-api/internal/httpx"
	"github.com/aulansah/medikita-api/internal/middleware"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Create godoc: POST /api/v1/doctor/appointments/:appointmentId/medical-record (DOCTOR)
func (h *Handler) Create(c *fiber.Ctx) error {
	id, err := httpx.ParamUUID(c, "appointmentId")
	if err != nil {
		return err
	}
	var req CreateRecordRequest
	if err := httpx.BindAndValidate(c, &req); err != nil {
		return err
	}
	res, err := h.svc.Create(c.Context(), middleware.MustClaims(c).UserID, id, req)
	if err != nil {
		return err
	}
	return httpx.Created(c, "Rekam medis tersimpan", res)
}

// CreatePrescription godoc: POST /api/v1/doctor/appointments/:appointmentId/prescription (DOCTOR)
func (h *Handler) CreatePrescription(c *fiber.Ctx) error {
	id, err := httpx.ParamUUID(c, "appointmentId")
	if err != nil {
		return err
	}
	var req CreatePrescriptionRequest
	if err := httpx.BindAndValidate(c, &req); err != nil {
		return err
	}
	res, err := h.svc.CreatePrescription(c.Context(), middleware.MustClaims(c).UserID, id, req)
	if err != nil {
		return err
	}
	return httpx.Created(c, "Resep tersimpan", res)
}

// Get godoc: GET /api/v1/medical-records/:recordId
func (h *Handler) Get(c *fiber.Ctx) error {
	id, err := httpx.ParamUUID(c, "recordId")
	if err != nil {
		return err
	}
	res, err := h.svc.Get(c.Context(), middleware.MustClaims(c), id)
	if err != nil {
		return err
	}
	return httpx.OK(c, "Detail rekam medis", res)
}
