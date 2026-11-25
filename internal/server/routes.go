package server

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"

	"github.com/aulansah/medikita-api/internal/httpx"
	"github.com/aulansah/medikita-api/internal/middleware"
	"github.com/aulansah/medikita-api/internal/security"
)

// registerRoutes menyusun seluruh rute API. Dikelompokkan per role supaya
// aturan akses terbaca langsung dari struktur rute, bukan tersebar di handler.
func (s *Server) registerRoutes(db *gorm.DB) {
	s.App.Get("/healthz", s.health(db, false))
	s.App.Get("/readyz", s.health(db, true))
	s.App.Get("/docs", func(c *fiber.Ctx) error {
		c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
		return c.SendString(swaggerUIPage)
	})
	s.App.Get("/openapi.yaml", func(c *fiber.Ctx) error {
		c.Set(fiber.HeaderContentType, "application/yaml")
		return c.Send(openAPISpec)
	})

	v1 := s.App.Group("/api/v1")
	authed := middleware.Authenticate(s.Deps.Tokens)

	// Publik
	v1.Post("/auth/register", s.Deps.Auth.Register)
	v1.Post("/auth/login", s.Deps.Auth.Login)
	v1.Post("/auth/refresh", s.Deps.Auth.Refresh)

	// Role dipasang per rute, bukan lewat Group("") dengan middleware: group berawalan
	// kosong akan menempel ke seluruh /api/v1 dan ikut memblokir rute dokter/admin.
	patientOnly := middleware.RequireRole(security.RolePatient)

	// Semua role yang sudah login
	v1.Get("/me", authed, s.Deps.Auth.Me)
	v1.Put("/me", authed, patientOnly, s.Deps.Auth.UpdateProfile)
	v1.Get("/polyclinics", authed, s.Deps.Master.ListPolyclinics)
	v1.Get("/doctors", authed, s.Deps.Master.ListDoctors)
	v1.Get("/doctors/:doctorId", authed, s.Deps.Master.GetDoctor)
	v1.Get("/doctors/:doctorId/schedules", authed, s.Deps.Master.ListAvailability)
	v1.Get("/schedules/:scheduleId/queue", authed, s.Deps.Appointment.QueueBoard)
	v1.Get("/medical-records/:recordId", authed, s.Deps.MedicalRecord.Get)

	// Pasien. /appointments/me didaftarkan sebelum /appointments/:appointmentId,
	// karena Fiber mencocokkan rute sesuai urutan pendaftaran.
	v1.Post("/appointments", authed, patientOnly, s.Deps.Appointment.Book)
	v1.Get("/appointments/me", authed, patientOnly, s.Deps.Appointment.ListMine)
	v1.Patch("/appointments/:appointmentId/cancel", authed, patientOnly, s.Deps.Appointment.Cancel)
	v1.Get("/appointments/:appointmentId", authed, s.Deps.Appointment.Get)

	// Dokter
	doctorOnly := v1.Group("/doctor", authed, middleware.RequireRole(security.RoleDoctor))
	doctorOnly.Get("/appointments", s.Deps.Appointment.ListForDoctor)
	doctorOnly.Patch("/appointments/:appointmentId/status", s.Deps.Appointment.UpdateStatus)
	doctorOnly.Post("/appointments/:appointmentId/medical-record", s.Deps.MedicalRecord.Create)
	doctorOnly.Post("/appointments/:appointmentId/prescription", s.Deps.MedicalRecord.CreatePrescription)

	// Dokter dan admin boleh mencari obat (dokter untuk resep, admin untuk stok)
	v1.Get("/medicines", authed, middleware.RequireRole(security.RoleDoctor, security.RoleAdmin), s.Deps.Master.SearchMedicines)

	// Admin
	adminOnly := v1.Group("/admin", authed, middleware.RequireRole(security.RoleAdmin))
	adminOnly.Get("/appointments", s.Deps.Appointment.ListForAdmin)
	adminOnly.Post("/check-in", s.Deps.Appointment.CheckIn)
	adminOnly.Get("/doctors", s.Deps.Master.AdminListDoctors)
	adminOnly.Post("/doctors", s.Deps.Master.CreateDoctor)
	adminOnly.Put("/doctors/:doctorId", s.Deps.Master.UpdateDoctor)
	adminOnly.Delete("/doctors/:doctorId", s.Deps.Master.DeactivateDoctor)
	adminOnly.Get("/schedules", s.Deps.Master.ListSchedules)
	adminOnly.Post("/schedules", s.Deps.Master.CreateSchedule)
	adminOnly.Put("/schedules/:scheduleId", s.Deps.Master.UpdateSchedule)
	adminOnly.Delete("/schedules/:scheduleId", s.Deps.Master.DeactivateSchedule)
}

// health memisahkan liveness (proses hidup) dari readiness (dependensi siap),
// seperti yang dibutuhkan probe Kubernetes.
func (s *Server) health(db *gorm.DB, checkDeps bool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		status := fiber.Map{"status": "UP", "service": s.cfg.App.Name, "env": s.cfg.App.Env}
		if !checkDeps {
			return httpx.OK(c, "Service hidup", status)
		}
		ctx, cancel := context.WithTimeout(c.Context(), 3*time.Second)
		defer cancel()

		dbStatus := "UP"
		sqlDB, err := db.DB()
		if err != nil || sqlDB.PingContext(ctx) != nil {
			dbStatus = "DOWN"
		}
		cacheStatus := "UP"
		if err := s.cache.Ping(ctx); err != nil {
			cacheStatus = "DOWN"
		}
		status["database"] = dbStatus
		status["cache"] = cacheStatus
		if dbStatus == "DOWN" {
			status["status"] = "DOWN"
			return c.Status(fiber.StatusServiceUnavailable).JSON(httpx.Response{
				Success: false, Message: "Dependensi belum siap", Data: status,
			})
		}
		return httpx.OK(c, "Service siap", status)
	}
}
