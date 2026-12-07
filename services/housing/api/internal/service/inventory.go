// Package service provides functionality for service.
package service

import (
	"context"

	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/repository"
)

type Inventory struct {
	inventory *repository.InventoryRepository
}

func NewInventory(inventory *repository.InventoryRepository) *Inventory {
	return &Inventory{inventory: inventory}
}

func (s *Inventory) ListResidences(ctx context.Context, acct model.Account, campusID *int64) ([]model.Residence, error) {
	if !acct.CanReadInventory() {
		return nil, model.Forbidden("housing manager or supervisor only")
	}
	if err := acct.RequireCampus(); err != nil {
		return nil, err
	}
	campus := acct.CampusID
	campusID = &campus
	return s.inventory.ListResidences(ctx, campusID)
}

func (s *Inventory) ListDormUnits(ctx context.Context, acct model.Account, f model.DormUnitFilter) ([]model.DormUnit, error) {
	if !acct.CanReadInventory() {
		return nil, model.Forbidden("housing manager or supervisor only")
	}
	if err := acct.RequireCampus(); err != nil {
		return nil, err
	}
	campus := acct.CampusID
	f.CampusID = &campus
	if f.UnitType != nil && !isValidUnitType(*f.UnitType) {
		return nil, model.Invalid("unitType", "unknown_unit_type", "unknown dorm unit type")
	}
	if f.Occupancy != nil && !model.IsValidDormUnitOccupancy(*f.Occupancy) {
		return nil, model.Invalid("occupancy", "unknown_occupancy", "occupancy must be 'free' or 'occupied'")
	}
	return s.inventory.ListDormUnits(ctx, f)
}

func isValidUnitType(t string) bool {
	switch t {
	case "room", "apart", "corridor", "kitchen", "laundry":
		return true
	}
	return false
}
