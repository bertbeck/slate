package common

import (
	"strconv"

	"github.com/gin-gonic/gin"
)

const (
	DefaultPageSize = 50
	MaxPageSize     = 200
)

// Page is the pagination block returned with list responses.
type Page struct {
	Page       int   `json:"page"`
	PageSize   int   `json:"page_size"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"total_pages"`
}

// Pagination holds the parsed page/page_size query params.
type Pagination struct {
	Page     int
	PageSize int
}

func (p Pagination) Offset() int { return (p.Page - 1) * p.PageSize }
func (p Pagination) Limit() int  { return p.PageSize }

// Build produces the response pagination block for a known total.
func (p Pagination) Build(total int64) Page {
	totalPages := 0
	if p.PageSize > 0 {
		totalPages = int((total + int64(p.PageSize) - 1) / int64(p.PageSize))
	}
	return Page{Page: p.Page, PageSize: p.PageSize, Total: total, TotalPages: totalPages}
}

// ParsePagination reads `page` (1-based) and `page_size` (alias `size`) from the query string.
func ParsePagination(c *gin.Context) Pagination {
	page := QueryInt(c, "page", 1)
	if page < 1 {
		page = 1
	}
	size := QueryInt(c, "page_size", QueryInt(c, "size", DefaultPageSize))
	if size < 1 {
		size = DefaultPageSize
	}
	if size > MaxPageSize {
		size = MaxPageSize
	}
	return Pagination{Page: page, PageSize: size}
}

// QueryInt reads an integer query param with a fallback.
func QueryInt(c *gin.Context, key string, def int) int {
	raw := c.Query(key)
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return n
}
