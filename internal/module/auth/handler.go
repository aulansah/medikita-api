package auth

import (
	"github.com/gofiber/fiber/v2"

	"github.com/aulansah/medikita-api/internal/httpx"
	"github.com/aulansah/medikita-api/internal/middleware"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Register godoc: POST /api/v1/auth/register
func (h *Handler) Register(c *fiber.Ctx) error {
	var req RegisterRequest
	if err := httpx.BindAndValidate(c, &req); err != nil {
		return err
	}
	res, err := h.svc.Register(c.Context(), req)
	if err != nil {
		return err
	}
	return httpx.Created(c, "Registrasi berhasil", res)
}

// Login godoc: POST /api/v1/auth/login
func (h *Handler) Login(c *fiber.Ctx) error {
	var req LoginRequest
	if err := httpx.BindAndValidate(c, &req); err != nil {
		return err
	}
	res, err := h.svc.Login(c.Context(), req)
	if err != nil {
		return err
	}
	return httpx.OK(c, "Login berhasil", res)
}

// Refresh godoc: POST /api/v1/auth/refresh
func (h *Handler) Refresh(c *fiber.Ctx) error {
	var req RefreshRequest
	if err := httpx.BindAndValidate(c, &req); err != nil {
		return err
	}
	res, err := h.svc.Refresh(c.Context(), req)
	if err != nil {
		return err
	}
	return httpx.OK(c, "Token diperbarui", res)
}

// Me godoc: GET /api/v1/me
func (h *Handler) Me(c *fiber.Ctx) error {
	res, err := h.svc.Me(c.Context(), middleware.MustClaims(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, "Profil user", res)
}

// UpdateProfile godoc: PUT /api/v1/me
func (h *Handler) UpdateProfile(c *fiber.Ctx) error {
	var req UpdateProfileRequest
	if err := httpx.BindAndValidate(c, &req); err != nil {
		return err
	}
	res, err := h.svc.UpdateProfile(c.Context(), middleware.MustClaims(c), req)
	if err != nil {
		return err
	}
	return httpx.OK(c, "Profil diperbarui", res)
}
