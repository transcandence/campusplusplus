package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

type StayService interface {
	List(ctx context.Context, acct model.Account, f model.StayFilter) ([]model.Stay, error)
	Get(ctx context.Context, acct model.Account, id int64) (*model.Stay, error)
	GetMyStay(ctx context.Context, acct model.Account) (*model.Stay, error)
	Create(ctx context.Context, acct model.Account, in model.CreateStayParams) (*model.Stay, error)
	CheckIn(ctx context.Context, acct model.Account, id int64) (*model.Stay, error)
	CheckOut(ctx context.Context, acct model.Account, id int64) (*model.Stay, error)
	Cancel(ctx context.Context, acct model.Account, id int64, reason *string) (*model.Stay, error)
}

type InventoryService interface {
	ListResidences(ctx context.Context, campusID *int64) ([]model.Residence, error)
	ListDormUnits(ctx context.Context, f model.DormUnitFilter) ([]model.DormUnit, error)
}

type StaysHandler struct {
	stays     StayService
	inventory InventoryService
}

func NewStaysHandler(stays StayService, inventory InventoryService) *StaysHandler {
	return &StaysHandler{stays: stays, inventory: inventory}
}

func (h *StaysHandler) ListStays(c *gin.Context, params ListStaysParams) {
	f := model.StayFilter{
		StudentID:  params.StudentId,
		DormUnitID: params.DormUnitId,
		CampusID:   params.CampusId,
	}
	if params.Status != nil {
		status := model.StayStatus(*params.Status)
		f.Status = &status
	}

	stays, err := h.stays.List(c.Request.Context(), accountFrom(c), f)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, toAPIStays(stays))
}

func (h *StaysHandler) CreateStay(c *gin.Context) {
	var req CreateStayRequest
	if err := decodeStrict(c, &req); err != nil {
		respondProblem(c, http.StatusBadRequest, "invalid_body", "Malformed JSON body")
		return
	}

	stay, err := h.stays.Create(c.Request.Context(), accountFrom(c), model.CreateStayParams{
		StudentID:  req.StudentId,
		DormUnitID: req.DormUnitId,
		StartDate:  req.StartDate.Time,
		EndDate:    req.EndDate.Time,
	})
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, toAPIStay(*stay))
}

func (h *StaysHandler) GetStay(c *gin.Context, stayId int64) {
	stay, err := h.stays.Get(c.Request.Context(), accountFrom(c), stayId)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, toAPIStay(*stay))
}

func (h *StaysHandler) CheckInStay(c *gin.Context, stayId int64) {
	stay, err := h.stays.CheckIn(c.Request.Context(), accountFrom(c), stayId)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, toAPIStay(*stay))
}

func (h *StaysHandler) CheckOutStay(c *gin.Context, stayId int64) {
	stay, err := h.stays.CheckOut(c.Request.Context(), accountFrom(c), stayId)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, toAPIStay(*stay))
}

func (h *StaysHandler) CancelStay(c *gin.Context, stayId int64) {
	var req CancelStayRequest
	if err := decodeOptional(c, &req); err != nil {
		respondProblem(c, http.StatusBadRequest, "invalid_body", "Malformed JSON body")
		return
	}

	stay, err := h.stays.Cancel(c.Request.Context(), accountFrom(c), stayId, req.Reason)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, toAPIStay(*stay))
}

func (h *StaysHandler) GetMyStay(c *gin.Context) {
	stay, err := h.stays.GetMyStay(c.Request.Context(), accountFrom(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, toAPIStay(*stay))
}

func (h *StaysHandler) ListResidences(c *gin.Context, params ListResidencesParams) {
	residences, err := h.inventory.ListResidences(c.Request.Context(), params.CampusId)
	if err != nil {
		writeServiceError(c, err)
		return
	}

	out := make([]Residence, 0, len(residences))
	for _, r := range residences {
		out = append(out, Residence{
			Id:           r.ID,
			CampusId:     r.CampusID,
			Code:         r.Code,
			Name:         r.Name,
			GenderPolicy: ResidenceGenderPolicy(r.GenderPolicy),
		})
	}
	c.JSON(http.StatusOK, out)
}

func (h *StaysHandler) ListDormUnits(c *gin.Context, params ListDormUnitsParams) {
	f := model.DormUnitFilter{ResidenceID: params.ResidenceId, FloorID: params.FloorId}
	if params.UnitType != nil {
		unitType := string(*params.UnitType)
		f.UnitType = &unitType
	}

	units, err := h.inventory.ListDormUnits(c.Request.Context(), f)
	if err != nil {
		writeServiceError(c, err)
		return
	}

	out := make([]DormUnit, 0, len(units))
	for _, u := range units {
		out = append(out, DormUnit{
			Id:         u.ID,
			FloorId:    u.FloorID,
			UnitNumber: u.UnitNumber,
			Code:       u.Code,
			UnitType:   DormUnitType(u.UnitType),
			Capacity:   u.Capacity,
		})
	}
	c.JSON(http.StatusOK, out)
}

func (h *StaysHandler) Healthz(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func decodeStrict(c *gin.Context, dst any) error {
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func decodeOptional(c *gin.Context, dst any) error {
	if c.Request.Body == nil || c.Request.ContentLength == 0 {
		return nil
	}
	err := decodeStrict(c, dst)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func toAPIStay(s model.Stay) Stay {
	return Stay{
		Id:                 s.ID,
		StudentId:          s.StudentID,
		DormUnitId:         s.DormUnitID,
		StartDate:          openapi_types.Date{Time: s.StartDate},
		EndDate:            openapi_types.Date{Time: s.EndDate},
		Status:             StayStatus(s.Status),
		AssignedBy:         s.AssignedBy,
		CheckedInBy:        s.CheckedInBy,
		CheckedInAt:        s.CheckedInAt,
		CheckedOutBy:       s.CheckedOutBy,
		CheckedOutAt:       s.CheckedOutAt,
		CancelledBy:        s.CancelledBy,
		CancelledAt:        s.CancelledAt,
		CancellationReason: s.CancellationReason,
		CreatedAt:          s.CreatedAt,
		UpdatedAt:          s.UpdatedAt,
	}
}

func toAPIStays(stays []model.Stay) []Stay {
	out := make([]Stay, 0, len(stays))
	for _, s := range stays {
		out = append(out, toAPIStay(s))
	}
	return out
}
