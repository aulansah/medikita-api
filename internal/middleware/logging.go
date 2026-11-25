package middleware

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"
)

// RequestLogger mencatat satu baris per request dalam format terstruktur,
// lengkap dengan requestId supaya mudah dilacak lintas layanan.
func RequestLogger(log *zap.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		fields := []zap.Field{
			zap.String("requestId", RequestID(c)),
			zap.String("method", c.Method()),
			zap.String("path", c.Path()),
			zap.Int("status", c.Response().StatusCode()),
			zap.Duration("latency", time.Since(start)),
			zap.String("ip", c.IP()),
		}
		if claims, ok := ClaimsFrom(c); ok {
			fields = append(fields, zap.String("userId", claims.UserID.String()), zap.String("role", string(claims.Role)))
		}
		switch {
		case c.Response().StatusCode() >= 500:
			log.Error("request", fields...)
		case c.Response().StatusCode() >= 400:
			log.Warn("request", fields...)
		default:
			log.Info("request", fields...)
		}
		return err
	}
}
