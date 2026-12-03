package service

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/transcandence/campusplusplus/platform/go/auth"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

// fakeCleaningRepo implements CleaningRepository for service-level tests.
// Only the assignment path is exercised here; the other methods return zero
// values.
type fakeCleaningRepo struct {
	residenceCampusID int64
	residenceErr      error
	assignErr         error

	assigned          bool
	assignedUserID    int64
	assignedResidence int64

	rejectErr      error
	rejectedID     int64
	rejectedReason string
	rejectedBy     *int64
}

func (f *fakeCleaningRepo) CreateFromActiveStay(
	context.Context, int64, time.Time, model.CleaningSlot, int, int,
) (*model.CleaningRequest, error) {
	return nil, nil
}

func (f *fakeCleaningRepo) ListRequestsByStudent(context.Context, int64) ([]model.CleaningRequest, error) {
	return nil, nil
}

func (f *fakeCleaningRepo) ListShiftsByOperator(context.Context, int64, time.Time) ([]model.CleaningShift, error) {
	return nil, nil
}

func (f *fakeCleaningRepo) ListTasksForOperator(context.Context, int64, model.TaskFilter) ([]model.CleaningTask, error) {
	return nil, nil
}

func (f *fakeCleaningRepo) ListTasksForSupervisor(context.Context, int64, model.TaskFilter) ([]model.CleaningTask, error) {
	return nil, nil
}

func (f *fakeCleaningRepo) StartTask(context.Context, int64, int64) (*model.CleaningTask, error) {
	return nil, nil
}

func (f *fakeCleaningRepo) CompleteTask(context.Context, int64, int64) (*model.CleaningTask, error) {
	return nil, nil
}

func (f *fakeCleaningRepo) AssignHousekeeper(
	_ context.Context, userID, residenceID int64,
) (*model.HousekeeperAssignment, error) {
	if f.assignErr != nil {
		return nil, f.assignErr
	}
	f.assigned = true
	f.assignedUserID = userID
	f.assignedResidence = residenceID
	return &model.HousekeeperAssignment{ID: 1, UserID: userID, ResidenceID: residenceID}, nil
}

func (f *fakeCleaningRepo) ResidenceCampus(context.Context, int64) (int64, error) {
	if f.residenceErr != nil {
		return 0, f.residenceErr
	}
	return f.residenceCampusID, nil
}

func (f *fakeCleaningRepo) RejectRequest(
	_ context.Context, requestID int64, reason string, rejectedBy *int64,
) (*model.CleaningRequest, error) {
	f.rejectedID = requestID
	f.rejectedReason = reason
	f.rejectedBy = rejectedBy
	if f.rejectErr != nil {
		return nil, f.rejectErr
	}
	return &model.CleaningRequest{ID: requestID, Status: model.CleaningRequestStatusRejected}, nil
}

type fakeDirectory struct {
	users map[int64]*model.DirectoryUser
	err   error
}

func (f *fakeDirectory) Lookup(_ context.Context, userID int64) (*model.DirectoryUser, error) {
	if f.err != nil {
		return nil, f.err
	}
	u, ok := f.users[userID]
	if !ok {
		return nil, model.ErrStudentNotFound
	}
	return u, nil
}

func managerAccount(campusID int64) model.Account {
	return model.Account{
		UserID:     10,
		CampusID:   campusID,
		Role:       "worker",
		WorkerRole: auth.WorkerRoleHousingManager,
	}
}

func operatorUser(id, campusID int64, status string) *model.DirectoryUser {
	return &model.DirectoryUser{
		ID:         id,
		CampusID:   campusID,
		Role:       "worker",
		WorkerRole: string(auth.WorkerRoleHousekeeperOperator),
		Status:     status,
	}
}

func TestAssignHousekeeper(t *testing.T) {
	const (
		operatorID  = int64(20)
		residenceID = int64(30)
		campusID    = int64(1)
	)

	tests := []struct {
		name       string
		acct       model.Account
		userID     int64
		repo       *fakeCleaningRepo
		directory  IdentityDirectory
		wantErr    error
		wantStatus int
		wantAssign bool
	}{
		{
			name:       "accepts active operator on the residence campus",
			acct:       managerAccount(campusID),
			userID:     operatorID,
			repo:       &fakeCleaningRepo{residenceCampusID: campusID},
			directory:  &fakeDirectory{users: map[int64]*model.DirectoryUser{operatorID: operatorUser(operatorID, campusID, "active")}},
			wantAssign: true,
		},
		{
			name:       "rejects a student",
			acct:       managerAccount(campusID),
			userID:     21,
			repo:       &fakeCleaningRepo{residenceCampusID: campusID},
			directory:  &fakeDirectory{users: map[int64]*model.DirectoryUser{21: {ID: 21, CampusID: campusID, Role: "student", Status: "active"}}},
			wantErr:    model.ErrAssignmentUserNotOperator,
			wantAssign: false,
		},
		{
			name:       "rejects a housekeeper supervisor",
			acct:       managerAccount(campusID),
			userID:     22,
			repo:       &fakeCleaningRepo{residenceCampusID: campusID},
			directory:  &fakeDirectory{users: map[int64]*model.DirectoryUser{22: {ID: 22, CampusID: campusID, Role: "worker", WorkerRole: string(auth.WorkerRoleHousekeeperSupervisor), Status: "active"}}},
			wantErr:    model.ErrAssignmentUserNotOperator,
			wantAssign: false,
		},
		{
			name:       "rejects an inactive operator",
			acct:       managerAccount(campusID),
			userID:     23,
			repo:       &fakeCleaningRepo{residenceCampusID: campusID},
			directory:  &fakeDirectory{users: map[int64]*model.DirectoryUser{23: operatorUser(23, campusID, "suspended")}},
			wantErr:    model.ErrAssignmentUserInactive,
			wantAssign: false,
		},
		{
			name:       "rejects an unknown user",
			acct:       managerAccount(campusID),
			userID:     999,
			repo:       &fakeCleaningRepo{residenceCampusID: campusID},
			directory:  &fakeDirectory{users: map[int64]*model.DirectoryUser{}},
			wantErr:    model.ErrAssignmentUserNotFound,
			wantAssign: false,
		},
		{
			name:       "rejects an operator from another campus",
			acct:       managerAccount(campusID),
			userID:     24,
			repo:       &fakeCleaningRepo{residenceCampusID: campusID},
			directory:  &fakeDirectory{users: map[int64]*model.DirectoryUser{24: operatorUser(24, 2, "active")}},
			wantErr:    model.ErrAssignmentCampusMismatch,
			wantAssign: false,
		},
		{
			name:       "rejects a residence outside the manager campus",
			acct:       managerAccount(campusID),
			userID:     operatorID,
			repo:       &fakeCleaningRepo{residenceCampusID: 2},
			directory:  &fakeDirectory{users: map[int64]*model.DirectoryUser{operatorID: operatorUser(operatorID, campusID, "active")}},
			wantErr:    model.ErrAssignmentResidenceForbidden,
			wantAssign: false,
		},
		{
			name:       "rejects a manager without campus scope",
			acct:       managerAccount(0),
			userID:     operatorID,
			repo:       &fakeCleaningRepo{residenceCampusID: campusID},
			directory:  &fakeDirectory{users: map[int64]*model.DirectoryUser{operatorID: operatorUser(operatorID, campusID, "active")}},
			wantStatus: http.StatusForbidden,
			wantAssign: false,
		},
		{
			name:       "rejects a non-manager account",
			acct:       model.Account{UserID: 11, CampusID: campusID, Role: "student"},
			userID:     operatorID,
			repo:       &fakeCleaningRepo{residenceCampusID: campusID},
			directory:  &fakeDirectory{users: map[int64]*model.DirectoryUser{operatorID: operatorUser(operatorID, campusID, "active")}},
			wantStatus: http.StatusForbidden,
			wantAssign: false,
		},
		{
			name:       "reports an unknown residence",
			acct:       managerAccount(campusID),
			userID:     operatorID,
			repo:       &fakeCleaningRepo{residenceErr: model.ErrResidenceNotFound},
			directory:  &fakeDirectory{users: map[int64]*model.DirectoryUser{operatorID: operatorUser(operatorID, campusID, "active")}},
			wantErr:    model.ErrResidenceNotFound,
			wantAssign: false,
		},
		{
			name:       "propagates a directory outage",
			acct:       managerAccount(campusID),
			userID:     operatorID,
			repo:       &fakeCleaningRepo{residenceCampusID: campusID},
			directory:  &fakeDirectory{err: model.ErrDirectoryUnavailable},
			wantErr:    model.ErrDirectoryUnavailable,
			wantAssign: false,
		},
		{
			name:       "fails closed when the directory is not configured",
			acct:       managerAccount(campusID),
			userID:     operatorID,
			repo:       &fakeCleaningRepo{residenceCampusID: campusID},
			directory:  nil,
			wantErr:    model.ErrDirectoryMisconfigured,
			wantAssign: false,
		},
		{
			name:       "propagates an insert conflict",
			acct:       managerAccount(campusID),
			userID:     operatorID,
			repo:       &fakeCleaningRepo{residenceCampusID: campusID, assignErr: model.ErrAssignmentExists},
			directory:  &fakeDirectory{users: map[int64]*model.DirectoryUser{operatorID: operatorUser(operatorID, campusID, "active")}},
			wantErr:    model.ErrAssignmentExists,
			wantAssign: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewCleaningService(tc.repo, tc.directory, time.UTC)

			got, err := svc.AssignHousekeeper(context.Background(), tc.acct, tc.userID, residenceID)

			if tc.wantStatus != 0 {
				var appErr *model.AppError
				if !errors.As(err, &appErr) {
					t.Fatalf("expected *model.AppError, got %v", err)
				}
				if appErr.Status != tc.wantStatus {
					t.Fatalf("status = %d, want %d", appErr.Status, tc.wantStatus)
				}
			} else if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if tc.repo.assigned != tc.wantAssign {
				t.Fatalf("assigned = %v, want %v", tc.repo.assigned, tc.wantAssign)
			}
			if tc.wantAssign {
				if got == nil {
					t.Fatal("expected an assignment")
				}
				if tc.repo.assignedUserID != tc.userID || tc.repo.assignedResidence != residenceID {
					t.Fatalf("repo got user=%d residence=%d, want user=%d residence=%d",
						tc.repo.assignedUserID, tc.repo.assignedResidence, tc.userID, residenceID)
				}
			}
		})
	}
}

func TestRejectCleaningRequest(t *testing.T) {
	repo := &fakeCleaningRepo{}
	svc := NewCleaningService(repo, nil, time.UTC)

	req, err := svc.Reject(context.Background(), 7, model.RejectionReasonNoCapacity, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.Status != model.CleaningRequestStatusRejected {
		t.Fatalf("status = %q, want rejected", req.Status)
	}
	if repo.rejectedID != 7 || repo.rejectedReason != model.RejectionReasonNoCapacity {
		t.Fatalf("repo got id=%d reason=%q", repo.rejectedID, repo.rejectedReason)
	}

	_, err = svc.Reject(context.Background(), 8, "not-a-reason", nil)
	var appErr *model.AppError
	if !errors.As(err, &appErr) || appErr.Code != "invalid_rejection_reason" {
		t.Fatalf("expected invalid_rejection_reason, got %v", err)
	}

	repoWithErr := &fakeCleaningRepo{rejectErr: model.ErrCleaningRequestNotFound}
	svcWithErr := NewCleaningService(repoWithErr, nil, time.UTC)
	if _, err := svcWithErr.Reject(context.Background(), 9, model.RejectionReasonExpired, nil); !errors.Is(err, model.ErrCleaningRequestNotFound) {
		t.Fatalf("err = %v, want ErrCleaningRequestNotFound", err)
	}
}

func TestListTasksForSupervisorRequiresCampusAndRole(t *testing.T) {
	svc := NewCleaningService(&fakeCleaningRepo{}, nil, time.UTC)

	tests := []struct {
		name     string
		acct     model.Account
		wantCode string
	}{
		{
			name: "accepts a supervisor with a campus",
			acct: model.Account{
				UserID: 1, CampusID: 1, Role: "worker",
				WorkerRole: auth.WorkerRoleHousekeeperSupervisor,
			},
		},
		{
			name: "rejects a supervisor without a campus",
			acct: model.Account{
				UserID: 1, CampusID: 0, Role: "worker",
				WorkerRole: auth.WorkerRoleHousekeeperSupervisor,
			},
			wantCode: "forbidden",
		},
		{
			name: "rejects a non-supervisor role",
			acct: model.Account{
				UserID: 1, CampusID: 1, Role: "worker",
				WorkerRole: auth.WorkerRoleHousingManager,
			},
			wantCode: "forbidden",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.ListTasksForSupervisor(context.Background(), tc.acct, model.TaskFilter{})

			if tc.wantCode == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}

			var appErr *model.AppError
			if !errors.As(err, &appErr) {
				t.Fatalf("expected *model.AppError, got %v", err)
			}
			if appErr.Code != tc.wantCode {
				t.Fatalf("code = %q, want %q", appErr.Code, tc.wantCode)
			}
		})
	}
}
