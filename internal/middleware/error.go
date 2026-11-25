package middleware

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"

	"github.com/aulansah/medikita-api/internal/httpx"
)

// ErrorHandler adalah satu-satunya tempat error diubah menjadi response.
// Error bisnis (AppError) tampil apa adanya; error lain dicatat lengkap di log
// tetapi dibalas pesan umum supaya detail internal tidak bocor ke klien.
func ErrorHandler(log *zap.Logger) fiber.ErrorHandler {
	return func(c *fiber.Ctx, err error) error {
		reqID := RequestID(c)

		if appErr, ok := httpx.As(err); ok {
			if appErr.Code == httpx.CodeInternal {
				log.Error("kesalahan internal", zap.String("requestId", reqID), zap.Error(appErr))
			}
			body := httpx.Response{Success: false, Message: appErr.Message, Errors: appErr.Fields}
			if len(body.Errors) == 0 {
				body.Errors = []httpx.FieldErr{{Code: appErr.Code, Message: appErr.Message}}
			}
			return c.Status(appErr.HTTPStatus()).JSON(body)
		}

		var fiberErr *fiber.Error
		if errors.As(err, &fiberErr) {
			code := httpx.CodeInternal
			switch fiberErr.Code {
			case fiber.StatusNotFound:
				code = httpx.CodeNotFound
			case fiber.StatusMethodNotAllowed:
				code = httpx.CodeNotFound
			case fiber.StatusRequestEntityTooLarge:
				code = httpx.CodeValidation
			}
			return c.Status(fiberErr.Code).JSON(httpx.Response{
				Success: false,
				Message: fiberErr.Message,
				Errors:  []httpx.FieldErr{{Code: code, Message: fiberErr.Message}},
			})
		}

		log.Error("kesalahan tidak terduga",
			zap.String("requestId", reqID),
			zap.String("path", c.Path()),
			zap.String("method", c.Method()),
			zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(httpx.Response{
			Success: false,
			Message: "Terjadi kesalahan di server",
			Errors:  []httpx.FieldErr{{Code: httpx.CodeInternal, Message: "Terjadi kesalahan di server"}},
		})
	}
}
