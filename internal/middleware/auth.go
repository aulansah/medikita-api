// Package middleware berisi middleware Fiber: autentikasi JWT, log request, dan penanganan error.
package middleware

import (
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/aulansah/medikita-api/internal/httpx"
	"github.com/aulansah/medikita-api/internal/security"
)

const claimsKey = "medikita_claims"

// Authenticate memastikan request membawa access token yang sah dan menyimpan klaimnya di context.
func Authenticate(tokens *security.TokenManager) fiber.Handler {
	return func(c *fiber.Ctx) error {
		header := c.Get(fiber.HeaderAuthorization)
		if header == "" || !strings.HasPrefix(strings.ToLower(header), "bearer ") {
			return httpx.New(httpx.CodeUnauthorized, "Token tidak ada. Sertakan header Authorization: Bearer <token>")
		}
		raw := strings.TrimSpace(header[len("Bearer "):])
		claims, err := tokens.Parse(raw, security.TokenAccess)
		if err != nil {
			// errors.Is, bukan ==, supaya tetap benar kalau error dibungkus di kemudian hari.
			switch {
			case errors.Is(err, security.ErrTokenExpired):
				return httpx.New(httpx.CodeUnauthorized, "Token sudah kedaluwarsa, silakan refresh")
			case errors.Is(err, security.ErrWrongType):
				return httpx.New(httpx.CodeUnauthorized, "Refresh token tidak bisa dipakai untuk endpoint ini")
			default:
				return httpx.New(httpx.CodeUnauthorized, "Token tidak valid")
			}
		}
		c.Locals(claimsKey, *claims)
		return c.Next()
	}
}

// RequireRole membatasi endpoint untuk role tertentu. Dipakai setelah Authenticate.
func RequireRole(roles ...security.Role) fiber.Handler {
	allowed := make(map[security.Role]struct{}, len(roles))
	for _, r := range roles {
		allowed[r] = struct{}{}
	}
	return func(c *fiber.Ctx) error {
		claims, ok := ClaimsFrom(c)
		if !ok {
			return httpx.New(httpx.CodeUnauthorized, "Token tidak ada")
		}
		if _, ok := allowed[claims.Role]; !ok {
			return httpx.New(httpx.CodeForbidden, "Role kamu tidak boleh mengakses endpoint ini")
		}
		return c.Next()
	}
}

// ClaimsFrom mengambil klaim JWT yang sudah diverifikasi dari context Fiber.
func ClaimsFrom(c *fiber.Ctx) (security.Claims, bool) {
	claims, ok := c.Locals(claimsKey).(security.Claims)
	return claims, ok
}

// MustClaims dipakai handler yang sudah pasti berada di belakang Authenticate.
func MustClaims(c *fiber.Ctx) security.Claims {
	claims, _ := ClaimsFrom(c)
	return claims
}

// RequestID membaca request id yang dipasang middleware requestid (Fiber v2 menyimpannya di Locals).
func RequestID(c *fiber.Ctx) string {
	if id, ok := c.Locals("requestid").(string); ok {
		return id
	}
	return ""
}
