package httpx

import "github.com/gofiber/fiber/v2"

const (
	defaultPage = 1
	defaultSize = 20
	maxSize     = 100
)

// Page adalah parameter paginasi yang sudah dibatasi, supaya klien tidak bisa meminta 1 juta baris.
type Page struct {
	Number int
	Size   int
}

func (p Page) Offset() int { return (p.Number - 1) * p.Size }

func PageFromQuery(c *fiber.Ctx) Page {
	page := c.QueryInt("page", defaultPage)
	if page < 1 {
		page = defaultPage
	}
	size := c.QueryInt("size", defaultSize)
	if size < 1 {
		size = defaultSize
	}
	if size > maxSize {
		size = maxSize
	}
	return Page{Number: page, Size: size}
}

func NewMeta(p Page, total int64) Meta {
	pages := 0
	if p.Size > 0 {
		pages = int((total + int64(p.Size) - 1) / int64(p.Size))
	}
	return Meta{Page: p.Number, Size: p.Size, TotalItems: total, TotalPages: pages}
}
