package httpx

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

var validate = newValidator()

func newValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	// Pakai nama field JSON di pesan error, bukan nama field Go.
	v.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name := strings.SplitN(fld.Tag.Get("json"), ",", 2)[0]
		if name == "" || name == "-" {
			return fld.Name
		}
		return name
	})
	// Validasi jam "HH:mm" dan tanggal "yyyy-MM-dd" dipakai di beberapa modul.
	_ = v.RegisterValidation("hhmm", func(fl validator.FieldLevel) bool {
		_, err := time.Parse("15:04", fl.Field().String())
		return err == nil
	})
	_ = v.RegisterValidation("isodate", func(fl validator.FieldLevel) bool {
		_, err := time.Parse("2006-01-02", fl.Field().String())
		return err == nil
	})
	return v
}

// BindAndValidate mengurai body JSON lalu memvalidasinya; error dikembalikan sebagai AppError.
func BindAndValidate(c *fiber.Ctx, dst any) error {
	if err := c.BodyParser(dst); err != nil {
		return Validation("Body request tidak bisa dibaca sebagai JSON")
	}
	return Validate(dst)
}

func Validate(dst any) error {
	if err := validate.Struct(dst); err != nil {
		var invalid *validator.InvalidValidationError
		if errors.As(err, &invalid) {
			return Wrap(CodeInternal, "Validasi gagal", err)
		}
		var verrs validator.ValidationErrors
		if errors.As(err, &verrs) {
			fields := make([]FieldErr, 0, len(verrs))
			for _, fe := range verrs {
				fields = append(fields, FieldErr{Field: fe.Field(), Code: CodeValidation, Message: message(fe)})
			}
			return Validation("Ada isian yang belum benar", fields...)
		}
		return Wrap(CodeInternal, "Validasi gagal", err)
	}
	return nil
}

// message menerjemahkan aturan validator ke kalimat Indonesia.
func message(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return fmt.Sprintf("%s wajib diisi", fe.Field())
	case "email":
		return "Format email tidak valid"
	case "min":
		return fmt.Sprintf("%s minimal %s", fe.Field(), fe.Param())
	case "max":
		return fmt.Sprintf("%s maksimal %s", fe.Field(), fe.Param())
	case "len":
		return fmt.Sprintf("%s harus %s karakter", fe.Field(), fe.Param())
	case "numeric":
		return fmt.Sprintf("%s hanya boleh angka", fe.Field())
	case "oneof":
		return fmt.Sprintf("%s harus salah satu dari: %s", fe.Field(), fe.Param())
	case "hhmm":
		return fmt.Sprintf("%s harus format jam HH:mm", fe.Field())
	case "isodate":
		return fmt.Sprintf("%s harus format tanggal yyyy-MM-dd", fe.Field())
	case "uuid", "uuid4":
		return fmt.Sprintf("%s harus UUID yang valid", fe.Field())
	default:
		return fmt.Sprintf("%s tidak memenuhi aturan %s", fe.Field(), fe.Tag())
	}
}

// ParamUUID membaca path parameter sebagai UUID dan memberi pesan yang jelas kalau salah bentuk.
func ParamUUID(c *fiber.Ctx, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Params(name))
	if err != nil {
		return uuid.Nil, Validation(fmt.Sprintf("Parameter %s harus berupa UUID", name))
	}
	return id, nil
}
