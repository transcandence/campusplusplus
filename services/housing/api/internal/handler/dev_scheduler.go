package handler

import (
	"context"
	"crypto/rsa"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/transcandence/campusplusplus/platform/go/auth"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/repository"
	schedulerjob "github.com/transcandence/campusplusplus/services/housing/api/internal/scheduler-job"
)

// DevScheduler is the slice of the scheduler runner the dev trigger needs.
type DevScheduler interface {
	PlanAllCampusesWithBudget(ctx context.Context, date time.Time, nmaxOverride int) ([]schedulerjob.CampusPlanResult, error)
}

// DevIdentityLookup is the Identity slice the dev trigger needs for its
// live account-status check (same check UserStatusMiddleware performs for
// the generated routes).
type DevIdentityLookup interface {
	Lookup(ctx context.Context, userID int64) (*model.DirectoryUser, error)
}

// DevRunSchedulerHandler serves POST /housing/dev/run-scheduler: run the
// daily plan for every campus right now instead of waiting for the 07:00
// loop. The route is registered only when ENV=dev (see cmd/server), so it
// does not exist in production. The date defaults to tomorrow in loc and
// can be overridden with ?date=YYYY-MM-DD.
func DevRunSchedulerHandler(sched DevScheduler, publicKey *rsa.PublicKey, identity DevIdentityLookup, loc *time.Location) gin.HandlerFunc {
	if loc == nil {
		loc = time.UTC
	}
	return func(c *gin.Context) {
		parts := strings.Fields(c.GetHeader("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			c.Header("WWW-Authenticate", `Bearer realm="campus-api"`)
			RespondProblem(c, http.StatusUnauthorized, "unauthorized", "Missing or malformed Authorization header")
			return
		}
		claims, err := auth.VerifyAccessToken(parts[1], publicKey)
		if err != nil {
			RespondProblem(c, http.StatusUnauthorized, "unauthorized", "Invalid or expired access token")
			return
		}
		if claims.Role != "worker" ||
			(claims.WorkerRole != auth.WorkerRoleHousekeeperSupervisor &&
				claims.WorkerRole != auth.WorkerRoleHousingManager) {
			RespondProblem(c, http.StatusForbidden, "forbidden", "Housekeeper supervisor or housing manager only")
			return
		}

		user, err := identity.Lookup(c.Request.Context(), claims.UserID)
		switch {
		case errors.Is(err, model.ErrStudentNotFound):
			RespondProblem(c, http.StatusUnauthorized, "unauthorized", "Authentication required")
			return
		case errors.Is(err, model.ErrDirectoryUnavailable), errors.Is(err, model.ErrDirectoryMisconfigured):
			RespondProblem(c, http.StatusServiceUnavailable, "identity_unavailable", "Cannot verify the account right now")
			return
		case err != nil:
			RespondProblem(c, http.StatusInternalServerError, "internal_error", "An unexpected error occurred")
			return
		}
		if user.Deleted || user.Status == "suspended" {
			RespondProblem(c, http.StatusForbidden, "account_suspended", "This account is suspended. Contact the administration.")
			return
		}

		date, err := devPlanDate(c, loc)
		if err != nil {
			RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
				"Invalid date", []FieldError{{
					Field:   "date",
					Code:    "invalid_date",
					Message: "date must be YYYY-MM-DD",
				}})
			return
		}

		nmaxOverride := 0
		if raw := c.Query("nmax"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 || n > 10000 {
				RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
					"Invalid nmax", []FieldError{{
						Field:   "nmax",
						Code:    "invalid_nmax",
						Message: "nmax must be an integer between 1 and 10000",
					}})
				return
			}
			nmaxOverride = n
		}

		results, err := sched.PlanAllCampusesWithBudget(c.Request.Context(), date, nmaxOverride)
		if err != nil {
			RespondProblem(c, http.StatusInternalServerError, "internal_error", "An unexpected error occurred")
			return
		}

		type campusOut struct {
			CampusID  int64  `json:"campusId"`
			Code      string `json:"code"`
			Status    string `json:"status"`
			Shifts    int    `json:"shifts"`
			Tasks     int    `json:"tasks"`
			Scheduled int    `json:"scheduled"`
			Rejected  int    `json:"rejected"`
			Error     string `json:"error,omitempty"`
		}
		out := make([]campusOut, 0, len(results))
		for _, res := range results {
			status := "planned"
			errText := ""
			switch {
			case errors.Is(res.Err, repository.ErrPlanAlreadyExists):
				status = "already_exists"
			case res.Err != nil:
				status = "failed"
				errText = res.Err.Error()
			}
			out = append(out, campusOut{
				CampusID:  res.CampusID,
				Code:      res.Code,
				Status:    status,
				Shifts:    res.Summary.Shifts,
				Tasks:     res.Summary.Tasks,
				Scheduled: res.Summary.Scheduled,
				Rejected:  res.Summary.Rejected,
				Error:     errText,
			})
		}
		c.JSON(http.StatusOK, gin.H{
			"date":     date.Format("2006-01-02"),
			"campuses": out,
		})
	}
}

// devPlanDate resolves the ?date= parameter (YYYY-MM-DD in loc) or defaults
// to tomorrow in loc, encoded as a UTC midnight like the service layer dates.
func devPlanDate(c *gin.Context, loc *time.Location) (time.Time, error) {
	if raw := c.Query("date"); raw != "" {
		parsed, err := time.ParseInLocation("2006-01-02", raw, loc)
		if err != nil {
			return time.Time{}, err
		}
		y, m, d := parsed.Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC), nil
	}
	now := time.Now().In(loc)
	y, m, d := now.Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC), nil
}
