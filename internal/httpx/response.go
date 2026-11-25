// Package httpx berisi kontrak HTTP bersama: amplop response, error bisnis, validasi, paginasi.
package httpx

import "github.com/gofiber/fiber/v2"

// Response adalah amplop seragam untuk semua endpoint (sukses maupun gagal).
type Response struct {
	Success bool       `json:"success"`
	Message string     `json:"message"`
	Data    any        `json:"data,omitempty"`
	Errors  []FieldErr `json:"errors,omitempty"`
	Meta    *Meta      `json:"meta,omitempty"`
}

// FieldErr menjelaskan satu kesalahan. Code memakai kode bisnis (QUOTA_FULL, ...) supaya
// klien mobile/web bisa bereaksi tanpa mem-parsing kalimat.
type FieldErr struct {
	Field   string `json:"field,omitempty"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Meta struct {
	Page       int   `json:"page"`
	Size       int   `json:"size"`
	TotalItems int64 `json:"totalItems"`
	TotalPages int   `json:"totalPages"`
}

func OK(c *fiber.Ctx, message string, data any) error {
	return c.Status(fiber.StatusOK).JSON(Response{Success: true, Message: message, Data: data})
}

func OKPaged(c *fiber.Ctx, message string, data any, meta Meta) error {
	return c.Status(fiber.StatusOK).JSON(Response{Success: true, Message: message, Data: data, Meta: &meta})
}

func Created(c *fiber.Ctx, message string, data any) error {
	return c.Status(fiber.StatusCreated).JSON(Response{Success: true, Message: message, Data: data})
}

func NoContent(c *fiber.Ctx) error {
	return c.SendStatus(fiber.StatusNoContent)
}
