package master

import (
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/aulansah/medikita-api/internal/httpx"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// ListPolyclinics godoc: GET /api/v1/polyclinics
func (h *Handler) ListPolyclinics(c *fiber.Ctx) error {
	res, err := h.svc.ListPolyclinics(c.Context())
	if err != nil {
		return err
	}
	return httpx.OK(c, "Daftar poliklinik", res)
}

// ListDoctors godoc: GET /api/v1/doctors?polyclinicId=&page=&size=
func (h *Handler) ListDoctors(c *fiber.Ctx) error {
	var polyclinicID *uuid.UUID
	if raw := c.Query("polyclinicId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return httpx.Validation("polyclinicId harus berupa UUID")
		}
		polyclinicID = &id
	}
	page := httpx.PageFromQuery(c)
	res, total, err := h.svc.ListDoctors(c.Context(), polyclinicID, page, true)
	if err != nil {
		return err
	}
	return httpx.OKPaged(c, "Daftar dokter", res, httpx.NewMeta(page, total))
}

// GetDoctor godoc: GET /api/v1/doctors/:doctorId
func (h *Handler) GetDoctor(c *fiber.Ctx) error {
	id, err := httpx.ParamUUID(c, "doctorId")
	if err != nil {
		return err
	}
	res, err := h.svc.GetDoctor(c.Context(), id)
	if err != nil {
		return err
	}
	return httpx.OK(c, "Detail dokter", res)
}

// ListAvailability godoc: GET /api/v1/doctors/:doctorId/schedules?date=
func (h *Handler) ListAvailability(c *fiber.Ctx) error {
	id, err := httpx.ParamUUID(c, "doctorId")
	if err != nil {
		return err
	}
	res, err := h.svc.ListAvailability(c.Context(), id, c.Query("date"))
	if err != nil {
		return err
	}
	return httpx.OK(c, "Jadwal dan sisa kuota", res)
}

// SearchMedicines godoc: GET /api/v1/medicines?q=&page=&size=
func (h *Handler) SearchMedicines(c *fiber.Ctx) error {
	page := httpx.PageFromQuery(c)
	res, total, err := h.svc.SearchMedicines(c.Context(), c.Query("q"), page)
	if err != nil {
		return err
	}
	return httpx.OKPaged(c, "Daftar obat", res, httpx.NewMeta(page, total))
}

// AdminListDoctors godoc: GET /api/v1/admin/doctors (termasuk yang nonaktif)
func (h *Handler) AdminListDoctors(c *fiber.Ctx) error {
	page := httpx.PageFromQuery(c)
	res, total, err := h.svc.ListDoctors(c.Context(), nil, page, false)
	if err != nil {
		return err
	}
	return httpx.OKPaged(c, "Daftar dokter", res, httpx.NewMeta(page, total))
}

// CreateDoctor godoc: POST /api/v1/admin/doctors
func (h *Handler) CreateDoctor(c *fiber.Ctx) error {
	var req CreateDoctorRequest
	if err := httpx.BindAndValidate(c, &req); err != nil {
		return err
	}
	res, err := h.svc.CreateDoctor(c.Context(), req)
	if err != nil {
		return err
	}
	return httpx.Created(c, "Dokter ditambahkan", res)
}

// UpdateDoctor godoc: PUT /api/v1/admin/doctors/:doctorId
func (h *Handler) UpdateDoctor(c *fiber.Ctx) error {
	id, err := httpx.ParamUUID(c, "doctorId")
	if err != nil {
		return err
	}
	var req UpdateDoctorRequest
	if err := httpx.BindAndValidate(c, &req); err != nil {
		return err
	}
	res, err := h.svc.UpdateDoctor(c.Context(), id, req)
	if err != nil {
		return err
	}
	return httpx.OK(c, "Data dokter diperbarui", res)
}

// DeactivateDoctor godoc: DELETE /api/v1/admin/doctors/:doctorId
func (h *Handler) DeactivateDoctor(c *fiber.Ctx) error {
	id, err := httpx.ParamUUID(c, "doctorId")
	if err != nil {
		return err
	}
	if err := h.svc.DeactivateDoctor(c.Context(), id); err != nil {
		return err
	}
	return httpx.NoContent(c)
}

// ListSchedules godoc: GET /api/v1/admin/schedules?doctorId=
func (h *Handler) ListSchedules(c *fiber.Ctx) error {
	raw := c.Query("doctorId")
	if raw == "" {
		return httpx.Validation("Parameter doctorId wajib diisi")
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return httpx.Validation("doctorId harus berupa UUID")
	}
	res, err := h.svc.ListSchedules(c.Context(), id, false)
	if err != nil {
		return err
	}
	return httpx.OK(c, "Daftar jadwal", res)
}

// CreateSchedule godoc: POST /api/v1/admin/schedules
func (h *Handler) CreateSchedule(c *fiber.Ctx) error {
	var req ScheduleRequest
	if err := httpx.BindAndValidate(c, &req); err != nil {
		return err
	}
	res, err := h.svc.CreateSchedule(c.Context(), req)
	if err != nil {
		return err
	}
	return httpx.Created(c, "Jadwal ditambahkan", res)
}

// UpdateSchedule godoc: PUT /api/v1/admin/schedules/:scheduleId
func (h *Handler) UpdateSchedule(c *fiber.Ctx) error {
	id, err := httpx.ParamUUID(c, "scheduleId")
	if err != nil {
		return err
	}
	var req ScheduleRequest
	if err := httpx.BindAndValidate(c, &req); err != nil {
		return err
	}
	res, err := h.svc.UpdateSchedule(c.Context(), id, req)
	if err != nil {
		return err
	}
	return httpx.OK(c, "Jadwal diperbarui", res)
}

// DeactivateSchedule godoc: DELETE /api/v1/admin/schedules/:scheduleId
func (h *Handler) DeactivateSchedule(c *fiber.Ctx) error {
	id, err := httpx.ParamUUID(c, "scheduleId")
	if err != nil {
		return err
	}
	if err := h.svc.DeactivateSchedule(c.Context(), id); err != nil {
		return err
	}
	return httpx.NoContent(c)
}
