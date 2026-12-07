// Package model contains the housing domain types shared by the repository,
// service and handler layers.
package model

// DirectoryUser is the subset of Identity user data housing needs to make
// authorization and integrity decisions. It mirrors the fields returned by
// identity.v1.InternalIdentityService/GetStudent.
type DirectoryUser struct {
	ID         int64
	Gender     string
	CampusID   int64
	Role       string
	WorkerRole string
	Status     string
	Deleted    bool
}

// DirectoryUserProfile is a richer Identity user view used for manager-facing
// lookups (e.g. finding a student/guest by email before assigning a stay).
type DirectoryUserProfile struct {
	ID        int64
	Email     string
	FirstName string
	LastName  string
	Role      string
	CampusID  int64
	Status    string
	Gender    string
}
