// Package model contains the housing domain types shared by the repository,
// service and handler layers.
package model

type DirectoryUser struct {
	ID               int64
	Gender           string
	CampusID         int64
	Role             string
	WorkerRole       string
	Status           string
	Deleted          bool
	PartnerCompanyID *int64
}

type DirectoryUserProfile struct {
	ID         int64
	Email      string
	FirstName  string
	LastName   string
	Role       string
	WorkerRole string
	CampusID   int64
	Status     string
	Gender     string
}
