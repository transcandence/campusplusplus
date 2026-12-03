package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

type problemBody struct {
	Status int    `json:"status"`
	Code   string `json:"code"`
	Errors []struct {
		Field   string `json:"field"`
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
}

func TestWriteServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
		wantField  string
		wantErrCde string
	}{
		{
			name:       "inactive student",
			err:        model.Invalid("studentId", "inactive_student", "student account must be active"),
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "inactive_student",
			wantField:  "studentId",
			wantErrCde: "inactive_student",
		},
		{
			name:       "invalid student role",
			err:        model.Invalid("studentId", "invalid_student_role", "user must have role=student"),
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "invalid_student_role",
			wantField:  "studentId",
			wantErrCde: "invalid_student_role",
		},
		{
			name:       "student campus mismatch",
			err:        model.Invalid("studentId", "student_campus_mismatch", "student and unit must belong to the same campus"),
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "student_campus_mismatch",
			wantField:  "studentId",
			wantErrCde: "student_campus_mismatch",
		},
		{
			name:       "student stay overlap",
			err:        model.Conflict("student_stay_overlap", "student already has a stay overlapping these dates"),
			wantStatus: http.StatusConflict,
			wantCode:   "student_stay_overlap",
		},
		{
			name:       "no campus scope",
			err:        model.Forbidden("account has no campus scope"),
			wantStatus: http.StatusForbidden,
			wantCode:   "forbidden",
		},
		{
			name:       "identity unavailable",
			err:        model.Unavailable("identity_unavailable", "cannot validate the student right now"),
			wantStatus: http.StatusServiceUnavailable,
			wantCode:   "identity_unavailable",
		},
		{
			name:       "plain error",
			err:        errors.New("boom"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal_error",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/housing/stays", nil)

			writeServiceError(c, tc.err)

			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, tc.wantStatus)
			}

			var body problemBody
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if body.Code != tc.wantCode {
				t.Fatalf("code = %q, want %q", body.Code, tc.wantCode)
			}
			if tc.wantErrCde != "" {
				if len(body.Errors) != 1 {
					t.Fatalf("errors length = %d, want 1", len(body.Errors))
				}
				if body.Errors[0].Code != tc.wantErrCde {
					t.Fatalf("errors[0].code = %q, want %q", body.Errors[0].Code, tc.wantErrCde)
				}
				if body.Errors[0].Field != tc.wantField {
					t.Fatalf("errors[0].field = %q, want %q", body.Errors[0].Field, tc.wantField)
				}
			}
		})
	}
}
