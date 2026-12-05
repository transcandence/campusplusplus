// Package model provides functionality for model.
package model

import (
	"time"

	"github.com/transcandence/campusplusplus/platform/go/auth"
)

type Affiliation string

const (
	Affiliation1337  Affiliation = "1337"
	AffiliationABS   Affiliation = "ABS"
	AffiliationFGSES Affiliation = "FGSES"
	AffiliationSHBM  Affiliation = "SHBM"
	AffiliationSAS   Affiliation = "SAS"
	AffiliationCC    Affiliation = "CC"
	AffiliationAEM   Affiliation = "AEM"
	AffiliationUM6P  Affiliation = "um6p"
)

// Valid reports whether a is a known affiliation.
func (a Affiliation) Valid() bool {
	switch a {
	case Affiliation1337, AffiliationABS, AffiliationFGSES, AffiliationSHBM,
		AffiliationSAS, AffiliationCC, AffiliationAEM, AffiliationUM6P:
		return true
	}
	return false
}

type Role string

const (
	RoleStudent Role = "student"
	RoleStaff   Role = "staff"
	RoleAdmin   Role = "admin"
	RoleGuest   Role = "guest"
	RoleWorker  Role = "worker"
)

// Valid reports whether r is a known user role.
func (r Role) Valid() bool {
	switch r {
	case RoleStudent, RoleStaff, RoleAdmin, RoleGuest, RoleWorker:
		return true
	}
	return false
}

type Status string

const (
	StatusPendingVerification Status = "pending_verification"
	StatusActive              Status = "active"
	StatusSuspended           Status = "suspended"
)

// Valid reports whether s is a known user status.
func (s Status) Valid() bool {
	switch s {
	case StatusPendingVerification, StatusActive, StatusSuspended:
		return true
	}
	return false
}

type RegisterInput struct {
	FullName    string
	Email       *string
	Phone       *string
	Password    *string
	UserType    string
	Gender      *string
	CampusID    int64
	Affiliation Affiliation
}

// UpdateMeInput carries the optional fields accepted by PUT /me.
// Nil means "leave the current value unchanged".
type UpdateMeInput struct {
	FullName  *string
	FirstName *string
	LastName  *string
	Gender    *string
	Email     *string
	Phone     *string
}

type User struct {
	ID           int64            `db:"id"`
	FirstName    string           `db:"first_name"`
	LastName     string           `db:"last_name"`
	Email        *string          `db:"email"`
	PhoneNumber  *string          `db:"phone_number"`
	Birthday     *time.Time       `db:"birthday"`
	Affiliation  Affiliation      `db:"affiliation"`
	Role         Role             `db:"role"`
	WorkerRole   *auth.WorkerRole `db:"worker_role"`
	Gender       *string          `db:"gender"`
	PasswordHash string           `db:"password_hash"`
	Nationality  *string          `db:"nationality"`
	Status       Status           `db:"status"`
	CampusID     int64            `db:"campus_id"`
	CreatedAt    time.Time        `db:"created_at"`
	UpdatedAt    time.Time        `db:"updated_at"`
}

type UserMe struct {
	ID          int64            `json:"id"`
	Email       string           `json:"email"`
	FirstName   string           `json:"firstName"`
	LastName    string           `json:"lastName"`
	Affiliation Affiliation      `json:"affiliation"`
	Role        Role             `json:"role"`
	WorkerRole  *auth.WorkerRole `json:"workerRole,omitempty"`
	Status      Status           `json:"status"`
	Campus      CampusCode       `json:"campus"`
	CreatedAt   time.Time        `json:"createdAt"`
}

func IsSelfRegisterRole(r Role) bool {
	switch r {
	case RoleStudent, RoleGuest:
		return true
	}
	return false
}

// WorkerRoleOrZero returns the user's worker role, or the zero value ("") for
// non-workers. Used when issuing tokens so the worker_role claim is empty
// (and omitted) for non-workers.
func (u *User) WorkerRoleOrZero() auth.WorkerRole {
	if u.WorkerRole == nil {
		return ""
	}
	return *u.WorkerRole
}

func (u *User) ToMe(campus CampusCode) UserMe {
	email := ""
	if u.Email != nil {
		email = *u.Email
	}
	return UserMe{
		ID: u.ID, Email: email, FirstName: u.FirstName, LastName: u.LastName,
		Affiliation: u.Affiliation, Role: u.Role, WorkerRole: u.WorkerRole, Status: u.Status,
		Campus: campus, CreatedAt: u.CreatedAt,
	}
}

// ListUsersFilter carries the admin user-list query parameters.
type ListUsersFilter struct {
	Q        string
	Role     *Role
	Status   *Status
	Campus   *string
	Page     int
	PageSize int
	Sort     string // already whitelisted by the handler; repository maps to a column
	Order    string // "asc" or "desc"
}

// UserAdminView is the admin-facing representation of a user. It must never
// include password hashes or token material.
type UserAdminView struct {
	ID          int64            `json:"id"`
	Email       string           `json:"email"`
	FirstName   string           `json:"firstName"`
	LastName    string           `json:"lastName"`
	Phone       *string          `json:"phone,omitempty"`
	Gender      *string          `json:"gender,omitempty"`
	Birthday    *string          `json:"birthday,omitempty"`
	Nationality *string          `json:"nationality,omitempty"`
	Affiliation Affiliation      `json:"affiliation"`
	Role        Role             `json:"role"`
	WorkerRole  *auth.WorkerRole `json:"workerRole,omitempty"`
	Status      Status           `json:"status"`
	Campus      CampusCode       `json:"campus"`
	CreatedAt   time.Time        `json:"createdAt"`
	UpdatedAt   time.Time        `json:"updatedAt"`
}

// AdminCreateUserInput carries the fields an admin may set when creating a user.
type AdminCreateUserInput struct {
	FullName    string
	Email       string
	Password    string
	Phone       *string
	Gender      *string
	Affiliation Affiliation
	CampusID    int64
	Role        Role
	WorkerRole  *auth.WorkerRole
	Status      Status
}

// AdminUpdateUserInput carries the fields an admin may change. A nil pointer
// means "leave unchanged"; the *Set booleans distinguish an explicit null
// (clear the column) from an absent field for the nullable columns.
type AdminUpdateUserInput struct {
	FirstName     *string
	LastName      *string
	Email         *string
	Phone         *string
	PhoneSet      bool
	Gender        *string
	GenderSet     bool
	Affiliation   *Affiliation
	CampusID      *int64
	Role          *Role
	WorkerRole    *auth.WorkerRole
	WorkerRoleSet bool
	Status        *Status
}

// IsAdmin reports whether the role is admin.
func IsAdmin(r Role) bool { return r == RoleAdmin }

// AdminGuard is a business-rule callback run inside the repository's admin
// write transaction, after the active-admin rows are locked, with the target
// user's current state and the count of OTHER active admins. A non-nil return
// aborts the transaction.
type AdminGuard func(target *User, otherActiveAdmins int) error
