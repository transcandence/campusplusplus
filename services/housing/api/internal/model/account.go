// Package model provides functionality for model.
package model

import "github.com/transcandence/campusplusplus/platform/go/auth"

type Account struct {
	UserID     int64
	CampusID   int64
	Role       string
	WorkerRole auth.WorkerRole
}

func (a Account) IsStudent() bool { return a.Role == "student" }

func (a Account) IsHousingManager() bool {
	return a.WorkerRole == auth.WorkerRoleHousingManager
}

func (a Account) IsHousekeeperSupervisor() bool {
	return a.WorkerRole == auth.WorkerRoleHousekeeperSupervisor
}

func (a Account) CanReadStays() bool {
	return a.IsHousingManager() || a.IsHousekeeperSupervisor()
}

func (a Account) CanReadInventory() bool {
	return a.IsHousingManager() || a.IsHousekeeperSupervisor()
}

func (a Account) CanManageStays() bool { return a.IsHousingManager() }

// RequireCampus rejects accounts that have no campus scope. A zero campus
// must never be interpreted as "all campuses".
func (a Account) RequireCampus() error {
	if a.CampusID <= 0 {
		return Forbidden("account has no campus scope")
	}
	return nil
}
