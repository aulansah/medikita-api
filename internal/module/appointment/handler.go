package appointment

import (
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/aulansah/medikita-api/internal/httpx"
	"github.com/aulansah/medikita-api/internal/middleware"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Book godoc: POST /api/v1/appointments (PATIENT)
func (h *Handler) Book(c *fiber.Ctx) error {
	var req CreateRequest
	if err := httpx.BindAndValidate(c, &req); err != nil {
		return err
	}
	// Header Idempotency-Key juga diterima, mengikuti kebiasaan umum REST API.
	if req.IdempotencyKey == "" {
		req.IdempotencyKey = c.Get("Idempotency-Key")
	}
	res, err := h.svc.Book(c.Context(), middleware.MustClaims(c).UserID, req)
	if err != nil {
		return err
	}
	return httpx.Created(c, "Booking berhasil", res)
}

// ListMine godoc: GET /api/v1/appointments/me?status=&page=&size= (PATIENT)
func (h *Handler) ListMine(c *fiber.Ctx) error {
	status, err := statusQuery(c)
	if err != nil {
		return err
	}
	page := httpx.PageFromQuery(c)
	res, total, err := h.svc.ListMine(c.Context(), middleware.MustClaims(c).UserID, status, page)
	if err != nil {
		return err
	}
	return httpx.OKPaged(c, "Riwayat kunjungan", res, httpx.NewMeta(page, total))
}

// Get godoc: GET /api/v1/appointments/:appointmentId
func (h *Handler) Get(c *fiber.Ctx) error {
	id, err := httpx.ParamUUID(c, "appointmentId")
	if err != nil {
		return err
	}
	res, err := h.svc.Get(c.Context(), middleware.MustClaims(c), id)
	if err != nil {
		return err
	}
	return httpx.OK(c, "Detail kunjungan", res)
}

// Cancel godoc: PATCH /api/v1/appointments/:appointmentId/cancel (PATIENT)
func (h *Handler) Cancel(c *fiber.Ctx) error {
	id, err := httpx.ParamUUID(c, "appointmentId")
	if err != nil {
		return err
	}
	res, err := h.svc.CancelByPatient(c.Context(), middleware.MustClaims(c).UserID, id)
	if err != nil {
		return err
	}
	return httpx.OK(c, "Booking dibatalkan", res)
}

// ListForDoctor godoc: GET /api/v1/doctor/appointments?date=&status= (DOCTOR)
func (h *Handler) ListForDoctor(c *fiber.Ctx) error {
	status, err := statusQuery(c)
	if err != nil {
		return err
	}
	page := httpx.PageFromQuery(c)
	res, total, err := h.svc.ListForDoctor(c.Context(), middleware.MustClaims(c).UserID, c.Query("date"), status, page)
	if err != nil {
		return err
	}
	return httpx.OKPaged(c, "Pasien hari ini", res, httpx.NewMeta(page, total))
}

// UpdateStatus godoc: PATCH /api/v1/doctor/appointments/:appointmentId/status (DOCTOR)
func (h *Handler) UpdateStatus(c *fiber.Ctx) error {
	id, err := httpx.ParamUUID(c, "appointmentId")
	if err != nil {
		return err
	}
	var req UpdateStatusRequest
	if err := httpx.BindAndValidate(c, &req); err != nil {
		return err
	}
	res, err := h.svc.UpdateStatusByDoctor(c.Context(), middleware.MustClaims(c).UserID, id, req.Status)
	if err != nil {
		return err
	}
	return httpx.OK(c, "Status kunjungan diperbarui", res)
}

// ListForAdmin godoc: GET /api/v1/admin/appointments?date=&doctorId=&status= (ADMIN)
func (h *Handler) ListForAdmin(c *fiber.Ctx) error {
	status, err := statusQuery(c)
	if err != nil {
		return err
	}
	var doctorID *uuid.UUID
	if raw := c.Query("doctorId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return httpx.Validation("doctorId harus berupa UUID")
		}
		doctorID = &id
	}
	page := httpx.PageFromQuery(c)
	res, total, err := h.svc.ListForAdmin(c.Context(), c.Query("date"), doctorID, status, page)
	if err != nil {
		return err
	}
	return httpx.OKPaged(c, "Antrian hari ini", res, httpx.NewMeta(page, total))
}

// CheckIn godoc: POST /api/v1/admin/check-in (ADMIN)
func (h *Handler) CheckIn(c *fiber.Ctx) error {
	var req CheckInRequest
	if err := httpx.BindAndValidate(c, &req); err != nil {
		return err
	}
	res, err := h.svc.CheckInByCode(c.Context(), req.Code)
	if err != nil {
		return err
	}
	return httpx.OK(c, "Check-in berhasil", res)
}

// QueueBoard godoc: GET /api/v1/schedules/:scheduleId/queue?date=
func (h *Handler) QueueBoard(c *fiber.Ctx) error {
	id, err := httpx.ParamUUID(c, "scheduleId")
	if err != nil {
		return err
	}
	res, err := h.svc.QueueBoard(c.Context(), id, c.Query("date"))
	if err != nil {
		return err
	}
	return httpx.OK(c, "Papan antrian", res)
}

func statusQuery(c *fiber.Ctx) (*Status, error) {
	raw := c.Query("status")
	if raw == "" {
		return nil, nil
	}
	s := Status(raw)
	if !s.Valid() {
		return nil, httpx.Validation("status harus salah satu dari BOOKED, CHECKED_IN, IN_PROGRESS, DONE, CANCELLED")
	}
	return &s, nil
}
