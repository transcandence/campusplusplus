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
	RoleAdmin   Role = "admin"
	RoleGuest   Role = "guest"
	RoleWorker  Role = "worker"
)

func (r Role) Valid() bool {
	switch r {
	case RoleStudent, RoleAdmin, RoleGuest, RoleWorker:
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

type UpdateMeInput struct {
	FullName  *string
	FirstName *string
	LastName  *string
	Gender    *string
	Email     *string
	Phone     *string
}

type User struct {
	ID               int64            `db:"id"`
	FirstName        string           `db:"first_name"`
	LastName         string           `db:"last_name"`
	Email            *string          `db:"email"`
	PhoneNumber      *string          `db:"phone_number"`
	Birthday         *time.Time       `db:"birthday"`
	Affiliation      Affiliation      `db:"affiliation"`
	Role             Role             `db:"role"`
	WorkerRole       *auth.WorkerRole `db:"worker_role"`
	Gender           *string          `db:"gender"`
	PasswordHash     string           `db:"password_hash"`
	Nationality      *string          `db:"nationality"`
	Status           Status           `db:"status"`
	CampusID         int64            `db:"campus_id"`
	CreatedAt        time.Time        `db:"created_at"`
	UpdatedAt        time.Time        `db:"updated_at"`
	DeletedAt        *time.Time       `db:"deleted_at"`
	PartnerCompanyID *int64           `db:"partner_company_id"`
}

type UserMe struct {
	ID          int64            `json:"id"`
	Email       string           `json:"email"`
	FirstName   string           `json:"firstName"`
	LastName    string           `json:"lastName"`
	Phone       *string          `json:"phone,omitempty"`
	Gender      *string          `json:"gender,omitempty"`
	Affiliation Affiliation      `json:"affiliation"`
	Role        Role             `json:"role"`
	WorkerRole  *auth.WorkerRole `json:"workerRole,omitempty"`
	Status      Status           `json:"status"`
	Campus      CampusCode       `json:"campus"`
	CreatedAt   time.Time        `json:"createdAt"`
}

func IsSelfRegisterRole(r Role) bool {
	return r == RoleStudent
}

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
		Phone: u.PhoneNumber, Gender: u.Gender,
		Affiliation: u.Affiliation, Role: u.Role, WorkerRole: u.WorkerRole, Status: u.Status,
		Campus: campus, CreatedAt: u.CreatedAt,
	}
}

type EmailVerificationState struct {
	TokenID      int64
	UserID       int64
	TokenHash    []byte
	ExpiresAt    time.Time
	ConsumedAt   *time.Time
	UserStatus   Status
	UserRole     Role
	UserDeleted  bool
	PasswordHash string
	Email        *string
	FirstName    string
	LastName     string
}
