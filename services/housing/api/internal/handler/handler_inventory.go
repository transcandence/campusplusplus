// Package handler provides functionality for handler.
package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

func (h *HousingHandler) ListResidences(c *gin.Context, params ListResidencesParams) {
	residences, err := h.inventory.ListResidences(c.Request.Context(), accountFrom(c), params.CampusId)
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

func (h *HousingHandler) ListDormUnits(c *gin.Context, params ListDormUnitsParams) {
	f := model.DormUnitFilter{ResidenceID: params.ResidenceId, FloorID: params.FloorId}
	if params.UnitType != nil {
		unitType := string(*params.UnitType)
		f.UnitType = &unitType
	}
	if params.Occupancy != nil {
		occupancy := model.DormUnitOccupancy(*params.Occupancy)
		f.Occupancy = &occupancy
	}

	units, err := h.inventory.ListDormUnits(c.Request.Context(), accountFrom(c), f)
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
