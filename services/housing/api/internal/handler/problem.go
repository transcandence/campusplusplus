// Package handler provides functionality for handler.
package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/transcandence/campusplusplus/platform/go/problem"
)

type FieldError struct {
	Field   string
	Code    string
	Message string
}

func RespondProblem(c *gin.Context, status int, code, detail string) {
	respondProblem(c, status, code, detail)
}

func RespondValidationProblem(c *gin.Context, status int, code, detail string, fields []FieldError) {
	p := ValidationProblem{
		Type:      "about:blank",
		Title:     http.StatusText(status),
		Status:    status,
		Code:      &code,
		Detail:    &detail,
		RequestId: problem.RequestID(c),
		Errors: make([]struct {
			Code    string  `json:"code"`
			Field   string  `json:"field"`
			Message *string `json:"message,omitempty"`
		}, 0, len(fields)),
	}

	for _, f := range fields {
		var message *string
		if f.Message != "" {
			m := f.Message
			message = &m
		}
		p.Errors = append(p.Errors, struct {
			Code    string  `json:"code"`
			Field   string  `json:"field"`
			Message *string `json:"message,omitempty"`
		}{
			Code:    f.Code,
			Field:   f.Field,
			Message: message,
		})
	}

	c.Header("Content-Type", "application/problem+json")
	c.JSON(status, p)
}
