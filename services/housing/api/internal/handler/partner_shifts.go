package handler

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/partner"
)

// PartnerShiftService is the slice of the cleaning service the partner surface
// needs. Keeping it narrow lets the handler be tested with a small fake.
type PartnerShiftService interface {
	ListPartnerShifts(
		ctx context.Context,
		companyID int64,
		date *time.Time,
		operatorID *int64,
	) ([]model.CleaningShift, error)
}

// PartnerShiftsHandler serves GET /api/v1/partner/shifts. The gateway has
// already authenticated the partner and injected the tenant headers; this
// handler trusts X-Partner-* only, never X-API-Key. The company it reads here
// is the only thing that decides which shifts are visible.
type PartnerShiftsHandler struct {
	shifts PartnerShiftService
}

func NewPartnerShiftsHandler(shifts PartnerShiftService) *PartnerShiftsHandler {
	return &PartnerShiftsHandler{shifts: shifts}
}

var _ partner.ServerInterface = (*PartnerShiftsHandler)(nil)

// partnerTenantFrom reads the tenant the gateway injected. Both the company and
// the campus must be present, mirroring the Identity partner surface, so a
// direct call without the gateway cannot accidentally be treated as a tenant.
func partnerTenantFrom(c *gin.Context) (companyID, campusID int64, ok bool) {
	company, err1 := strconv.ParseInt(c.GetHeader("X-Partner-Company-Id"), 10, 64)
	campus, err2 := strconv.ParseInt(c.GetHeader("X-Partner-Campus-Id"), 10, 64)
	if err1 != nil || err2 != nil || company <= 0 || campus <= 0 {
		return 0, 0, false
	}
	return company, campus, true
}

// partnerAuthChallenge is the challenge the public partner contract documents.
const partnerAuthChallenge = `ApiKey realm="campus-partner"`

func (h *PartnerShiftsHandler) ListPartnerShifts(c *gin.Context, params partner.ListPartnerShiftsParams) {
	companyID, _, ok := partnerTenantFrom(c)
	if !ok {
		c.Header("WWW-Authenticate", partnerAuthChallenge)
		RespondProblem(c, http.StatusUnauthorized, "unauthorized", "Missing partner tenant.")
		return
	}

	var date *time.Time
	if params.Date != nil {
		d := params.Date.Time
		date = &d
	}

	shifts, err := h.shifts.ListPartnerShifts(c.Request.Context(), companyID, date, params.OperatorId)
	if err != nil {
		RespondProblem(c, http.StatusInternalServerError, "internal_error", "An unexpected error occurred")
		return
	}

	out := make([]partner.CleaningShift, 0, len(shifts))
	for i := range shifts {
		// The partner contract requires operatorId, and the partner query inner
		// joins housekeeper_assignments on operator_id, so an unassigned shift
		// can never be returned here. Skip one defensively rather than
		// fabricate an operator id.
		if shifts[i].OperatorID == nil {
			continue
		}
		out = append(out, toPartnerShift(&shifts[i]))
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, out)
}

func toPartnerShift(s *model.CleaningShift) partner.CleaningShift {
	campusID := s.CampusID
	return partner.CleaningShift{
		Id:         s.ID,
		OperatorId: *s.OperatorID,
		ShiftDate:  openapi_types.Date{Time: s.ShiftDate},
		StartTime:  s.StartTime,
		EndTime:    s.EndTime,
		Status:     partner.ShiftStatus(s.Status),
		CampusId:   &campusID,
	}
}
