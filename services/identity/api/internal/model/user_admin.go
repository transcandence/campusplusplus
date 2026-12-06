package model

import (
	"time"

	"github.com/transcandence/campusplusplus/platform/go/auth"
)

type ListUsersFilter struct {
	Q        string
	Role     *Role
	Status   *Status
	Campus   *string
	Page     int
	PageSize int
	Sort     string
	Order    string
}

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

func IsAdmin(r Role) bool { return r == RoleAdmin }

type AdminGuard func(target *User, otherActiveAdmins int) error
