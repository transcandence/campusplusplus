// Package auth provides functionality for auth.
package auth

type WorkerRole string

const (
	WorkerRoleHousingManager        WorkerRole = "housing_manager"
	WorkerRoleHousekeeperSupervisor WorkerRole = "housekeeper_supervisor"
	WorkerRoleHousekeeperOperator   WorkerRole = "housekeeper_operator"
)

type WorkerLevel string

const (
	WorkerLevelManager    WorkerLevel = "manager"
	WorkerLevelSupervisor WorkerLevel = "supervisor"
	WorkerLevelOperator   WorkerLevel = "operator"
)

func (r WorkerRole) Level() WorkerLevel {
	switch r {
	case WorkerRoleHousingManager:
		return WorkerLevelManager
	case WorkerRoleHousekeeperSupervisor:
		return WorkerLevelSupervisor
	case WorkerRoleHousekeeperOperator:
		return WorkerLevelOperator
	default:
		return ""
	}
}

func (r WorkerRole) IsSupervisor() bool {
	l := r.Level()
	return l == WorkerLevelManager || l == WorkerLevelSupervisor
}

func (r WorkerRole) IsOperator() bool {
	return r.Level() == WorkerLevelOperator
}

func (r WorkerRole) Valid() bool {
	switch r {
	case WorkerRoleHousingManager, WorkerRoleHousekeeperSupervisor, WorkerRoleHousekeeperOperator:
		return true
	default:
		return false
	}
}
