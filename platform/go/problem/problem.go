// Package problem provides RFC 9457 Problem Details response helpers for
// HTTP services.
package problem

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// Problem is the RFC 9457 Problem Details response body.
type Problem struct {
	Type      string             `json:"type"`
	Title     string             `json:"title"`
	Status    int                `json:"status"`
	Code      *string            `json:"code,omitempty"`
	Detail    *string            `json:"detail,omitempty"`
	Instance  *string            `json:"instance,omitempty"`
	RequestId *openapi_types.UUID `json:"requestId,omitempty"`
}

// ValidationProblem extends Problem with field-level validation errors.
type ValidationProblem struct {
	Type      string             `json:"type"`
	Title     string             `json:"title"`
	Status    int                `json:"status"`
	Code      *string            `json:"code,omitempty"`
	Detail    *string            `json:"detail,omitempty"`
	Errors    []ValidationError  `json:"errors"`
	RequestId *openapi_types.UUID `json:"requestId,omitempty"`
}

// ValidationError describes a single field validation failure.
type ValidationError struct {
	Code    string  `json:"code"`
	Field   string  `json:"field"`
	Message *string `json:"message,omitempty"`
}

// RequestID extracts the request ID from the gin context and parses it
// as a UUID. Returns nil if not present or invalid.
func RequestID(c *gin.Context) *openapi_types.UUID {
	const contextRequestID = "requestId"
	parsed, err := uuid.Parse(c.GetString(contextRequestID))
	if err != nil {
		return nil
	}
	return &parsed
}

// WriteBody writes a JSON response with the given status and body, setting
// the Content-Type and X-Request-Id headers.
func WriteBody(c *gin.Context, status int, body any) {
	c.Header("Content-Type", "application/problem+json")
	if id := c.GetString("requestId"); id != "" {
		c.Header("X-Request-Id", id)
	}
	if status == http.StatusUnauthorized && c.Writer.Header().Get("WWW-Authenticate") == "" {
		c.Header("WWW-Authenticate", `Bearer realm="campus-api"`)
	}
	c.JSON(status, body)
}

// Respond writes an RFC 9457 Problem Details response.
func Respond(c *gin.Context, status int, code, detail string) {
	codePtr := code
	detailPtr := detail
	instance := c.Request.RequestURI
	WriteBody(c, status, Problem{
		Type:      "about:blank",
		Title:     http.StatusText(status),
		Status:    status,
		Code:      &codePtr,
		Detail:    &detailPtr,
		Instance:  &instance,
		RequestId: RequestID(c),
	})
}

// RespondValidation writes a validation error response with field-level details.
func RespondValidation(c *gin.Context, code, detail, field, fieldCode string) {
	message := detail
	WriteBody(c, http.StatusUnprocessableEntity, ValidationProblem{
		Type:      "about:blank",
		Title:     http.StatusText(http.StatusUnprocessableEntity),
		Status:    http.StatusUnprocessableEntity,
		Code:      &code,
		Detail:    &detail,
		Errors: []ValidationError{
			{Code: fieldCode, Field: field, Message: &message},
		},
		RequestId: RequestID(c),
	})
}
