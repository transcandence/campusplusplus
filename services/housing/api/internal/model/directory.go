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
