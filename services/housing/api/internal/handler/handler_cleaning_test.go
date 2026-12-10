package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

func TestRespondCreateCleaningError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{
			name:       "outside booking window",
			err:        model.ErrOutsideBookingWindow,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "outside_booking_window",
		},
		{
			name:       "sunday",
			err:        model.ErrSundayNoLiving,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "sunday_no_living",
		},
		{
			name:       "too soon",
			err:        model.ErrUnitCleanedRecently,
			wantStatus: http.StatusConflict,
			wantCode:   "cleaning_too_soon",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/housing/cleaning-requests", nil)

			respondCreateCleaningError(c, tc.err)

			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, tc.wantStatus)
			}
			if !strings.Contains(w.Body.String(), tc.wantCode) {
				t.Fatalf("body = %s, want code %q", w.Body.String(), tc.wantCode)
			}
		})
	}
}
