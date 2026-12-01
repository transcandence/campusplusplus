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

func (s *Inventory) ListResidences(ctx context.Context, campusID *int64) ([]model.Residence, error) {
	return s.inventory.ListResidences(ctx, campusID)
}

func (s *Inventory) ListDormUnits(ctx context.Context, f model.DormUnitFilter) ([]model.DormUnit, error) {
	if f.UnitType != nil && !isValidUnitType(*f.UnitType) {
		return nil, model.Invalid("unitType", "unknown_unit_type", "unknown dorm unit type")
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
