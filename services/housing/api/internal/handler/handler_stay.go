// Package handler provides functionality for handler.
package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

func (h *HousingHandler) ListStays(c *gin.Context, params ListStaysParams) {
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

func (h *HousingHandler) CreateStay(c *gin.Context) {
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

func (h *HousingHandler) GetStay(c *gin.Context, stayId int64) {
	stay, err := h.stays.Get(c.Request.Context(), accountFrom(c), stayId)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, toAPIStay(*stay))
}

func (h *HousingHandler) CheckInStay(c *gin.Context, stayId int64) {
	stay, err := h.stays.CheckIn(c.Request.Context(), accountFrom(c), stayId)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, toAPIStay(*stay))
}

func (h *HousingHandler) CheckOutStay(c *gin.Context, stayId int64) {
	stay, err := h.stays.CheckOut(c.Request.Context(), accountFrom(c), stayId)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, toAPIStay(*stay))
}

func (h *HousingHandler) CancelStay(c *gin.Context, stayId int64) {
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

func (h *HousingHandler) GetMyStay(c *gin.Context) {
	stay, err := h.stays.GetMyStay(c.Request.Context(), accountFrom(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, toAPIStay(*stay))
}

func (h *HousingHandler) LookupHousingUser(c *gin.Context, params LookupHousingUserParams) {
	user, err := h.stays.LookupUserByEmail(c.Request.Context(), accountFrom(c), string(params.Email))
	if err != nil {
		writeServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, HousingUserLookup{
		Id:         user.ID,
		Email:      openapi_types.Email(user.Email),
		FirstName:  user.FirstName,
		LastName:   user.LastName,
		Role:       HousingUserLookupRole(user.Role),
		WorkerRole: user.WorkerRole,
		CampusId:   user.CampusID,
		Status:     user.Status,
		Gender:     user.Gender,
	})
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
