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

func TestRespondAssignmentError(t *testing.T) {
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
			name:       "assignment already exists",
			err:        model.ErrAssignmentExists,
			wantStatus: http.StatusConflict,
			wantCode:   "assignment_exists",
		},
		{
			name:       "unknown residence",
			err:        model.ErrResidenceNotFound,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "unknown_residence",
			wantField:  "residenceId",
			wantErrCde: "unknown_residence",
		},
		{
			name:       "unknown user",
			err:        model.ErrAssignmentUserNotFound,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "validation_failed",
			wantField:  "userId",
			wantErrCde: "unknown_user",
		},
		{
			name:       "target is not an operator",
			err:        model.ErrAssignmentUserNotOperator,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "validation_failed",
			wantField:  "userId",
			wantErrCde: "invalid_operator",
		},
		{
			name:       "target is inactive",
			err:        model.ErrAssignmentUserInactive,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "validation_failed",
			wantField:  "userId",
			wantErrCde: "inactive_user",
		},
		{
			name:       "target is on another campus",
			err:        model.ErrAssignmentCampusMismatch,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "validation_failed",
			wantField:  "userId",
			wantErrCde: "campus_mismatch",
		},
		{
			name:       "residence is outside the manager campus",
			err:        model.ErrAssignmentResidenceForbidden,
			wantStatus: http.StatusForbidden,
			wantCode:   "forbidden",
		},
		{
			name:       "identity is unavailable",
			err:        model.ErrDirectoryUnavailable,
			wantStatus: http.StatusServiceUnavailable,
			wantCode:   "identity_unavailable",
		},
		{
			name:       "identity is misconfigured",
			err:        model.ErrDirectoryMisconfigured,
			wantStatus: http.StatusServiceUnavailable,
			wantCode:   "identity_unavailable",
		},
		{
			name:       "invalid input",
			err:        model.ErrInvalidInput,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "validation_failed",
			wantField:  "_",
			wantErrCde: "invalid_input",
		},
		{
			name:       "unexpected error",
			err:        errors.New("boom"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal_error",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/housing/housekeeper-assignments", nil)

			respondAssignmentError(c, tc.err)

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
