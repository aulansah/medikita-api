// Package server merakit seluruh dependensi menjadi aplikasi Fiber yang siap jalan.
package server

import (
	"context"
	"fmt"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/compress"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/fiber/v2/middleware/requestid"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/aulansah/medikita-api/internal/config"
	"github.com/aulansah/medikita-api/internal/database"
	"github.com/aulansah/medikita-api/internal/httpx"
	"github.com/aulansah/medikita-api/internal/middleware"
	"github.com/aulansah/medikita-api/internal/module/appointment"
	"github.com/aulansah/medikita-api/internal/module/auth"
	"github.com/aulansah/medikita-api/internal/module/master"
	"github.com/aulansah/medikita-api/internal/module/medicalrecord"
	"github.com/aulansah/medikita-api/internal/module/patient"
	"github.com/aulansah/medikita-api/internal/module/user"
	"github.com/aulansah/medikita-api/internal/security"
)

// Dependencies adalah hasil wiring semua modul; disimpan supaya test bisa memakainya langsung.
type Dependencies struct {
	Auth          *auth.Handler
	Master        *master.Handler
	Appointment   *appointment.Handler
	MedicalRecord *medicalrecord.Handler
	Tokens        *security.TokenManager
}

type Server struct {
	App   *fiber.App
	cfg   *config.Config
	log   *zap.Logger
	Deps  Dependencies
	cache database.Cache
}

// New merakit repository -> service -> handler (dependency injection manual, tanpa framework DI
// supaya alurnya terbaca dan tidak ada "sihir" saat debugging).
func New(cfg *config.Config, db *gorm.DB, cache database.Cache, log *zap.Logger) *Server {
	tx := database.NewTxManager(db)
	hasher := security.NewHasher(security.CostDefault)
	tokens := security.NewTokenManager(cfg.JWT.Secret, cfg.JWT.Issuer, cfg.JWT.AccessTTL, cfg.JWT.RefreshTTL)

	userRepo := user.NewGormRepository(db)
	patientRepo := patient.NewGormRepository(db)
	masterRepo := master.NewGormRepository(db)
	appointmentRepo := appointment.NewGormRepository(db)
	recordRepo := medicalrecord.NewGormRepository(db)

	masterSvc := master.NewService(masterRepo, userRepo, appointmentRepo, cache, tx, hasher, cfg.Redis.TTL, log)
	recordSvc := medicalrecord.NewService(recordRepo, appointmentRepo, masterRepo, patientRepo, tx, log)
	appointmentSvc := appointment.NewService(appointmentRepo, masterRepo, patientRepo, recordSvc, tx, log)
	authSvc := auth.NewService(userRepo, patientRepo, masterRepo, hasher, tokens, tx, log)

	deps := Dependencies{
		Auth:          auth.NewHandler(authSvc),
		Master:        master.NewHandler(masterSvc),
		Appointment:   appointment.NewHandler(appointmentSvc),
		MedicalRecord: medicalrecord.NewHandler(recordSvc),
		Tokens:        tokens,
	}

	app := fiber.New(fiber.Config{
		AppName:               cfg.App.Name,
		ErrorHandler:          middleware.ErrorHandler(log),
		ReadTimeout:           cfg.HTTP.ReadTimeout,
		WriteTimeout:          cfg.HTTP.WriteTimeout,
		BodyLimit:             cfg.HTTP.BodyLimitBytes,
		DisableStartupMessage: true,
	})

	app.Use(requestid.New())
	app.Use(recover.New(recover.Config{EnableStackTrace: !cfg.App.IsProduction()}))
	app.Use(compress.New())
	app.Use(cors.New(cors.Config{
		AllowOrigins: "*", // API publik untuk app mobile; ganti dengan daftar domain saat ada web
		AllowHeaders: "Origin, Content-Type, Accept, Authorization, Idempotency-Key",
		AllowMethods: "GET,POST,PUT,PATCH,DELETE,OPTIONS",
	}))
	app.Use(middleware.RequestLogger(log))
	app.Use(limiter.New(limiter.Config{
		Max:        cfg.HTTP.RateLimitMax,
		Expiration: cfg.HTTP.RateLimitWindow,
		LimitReached: func(c *fiber.Ctx) error {
			return httpx.New(httpx.CodeTooManyRequests, "Terlalu banyak permintaan, coba lagi sebentar lagi")
		},
	}))

	s := &Server{App: app, cfg: cfg, log: log, Deps: deps, cache: cache}
	s.registerRoutes(db)
	return s
}

func (s *Server) Listen() error {
	addr := fmt.Sprintf(":%d", s.cfg.HTTP.Port)
	s.log.Info("medikita-api siap menerima request",
		zap.String("addr", addr), zap.String("env", s.cfg.App.Env))
	return s.App.Listen(addr)
}

// Shutdown memberi waktu request yang sedang berjalan untuk selesai.
func (s *Server) Shutdown(ctx context.Context) error {
	done := make(chan error, 1)
	go func() { done <- s.App.Shutdown() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
