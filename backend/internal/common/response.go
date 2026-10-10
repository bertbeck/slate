package common

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
)

// ListResponse is the envelope used for collections.
type ListResponse struct {
	Data any   `json:"data"`
	Page *Page `json:"page,omitempty"`
}

// OK writes a 200 with the given body.
func OK(c *gin.Context, body any) { c.JSON(http.StatusOK, body) }

// Created writes a 201 with the given body.
func Created(c *gin.Context, body any) { c.JSON(http.StatusCreated, body) }

// NoContent writes a 204.
func NoContent(c *gin.Context) { c.Status(http.StatusNoContent) }

// List writes {"data": [...]} with no pagination block.
func List(c *gin.Context, data any) {
	c.JSON(http.StatusOK, ListResponse{Data: nonNil(data)})
}

// Paged writes {"data": [...], "page": {...}}.
func Paged(c *gin.Context, data any, page Page) {
	p := page
	c.JSON(http.StatusOK, ListResponse{Data: nonNil(data), Page: &p})
}

// Fail writes the canonical error envelope and aborts the chain.
func Fail(c *gin.Context, err error) {
	apiErr := AsAPIError(err)
	if apiErr.Status >= 500 {
		slog.Error("request failed",
			"path", c.FullPath(), "method", c.Request.Method,
			"code", apiErr.Code, "err", err.Error(),
			"request_id", c.GetString(RequestIDKey))
	}
	c.AbortWithStatusJSON(apiErr.Status, gin.H{"error": gin.H{
		"code":    apiErr.Code,
		"message": apiErr.Message,
	}})
}

func nonNil(data any) any {
	if data == nil {
		return []any{}
	}
	return data
}
