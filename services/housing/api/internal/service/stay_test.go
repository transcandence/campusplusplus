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

type fakeStudentDirectory struct {
	user *model.DirectoryUser
	err  error
}

func (f *fakeStudentDirectory) Lookup(context.Context, int64) (*model.DirectoryUser, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.user, nil
}

func studentUser(id, campusID int64, role, status, gender string) *model.DirectoryUser {
	return &model.DirectoryUser{
		ID:       id,
		CampusID: campusID,
		Role:     role,
		Status:   status,
		Gender:   gender,
	}
}

func TestCreateRejectsZeroCampus(t *testing.T) {
	// The repository is nil on purpose: the campus guard must reject before
	// any database access.
	svc := &Stays{}

	_, err := svc.Create(context.Background(), model.Account{
		UserID:     10,
		CampusID:   0,
		Role:       "worker",
		WorkerRole: auth.WorkerRoleHousingManager,
	}, model.CreateStayParams{
		StudentID:  42,
		DormUnitID: 1,
		StartDate:  time.Now(),
		EndDate:    time.Now().Add(24 * time.Hour),
	})

	var appErr *model.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("expected *model.AppError, got %v", err)
	}
	if appErr.Status != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", appErr.Status, http.StatusForbidden)
	}
}

func TestValidateStudent(t *testing.T) {
	const campusID = int64(1)
	unit := model.UnitWithPolicy{CampusID: campusID, GenderPolicy: "male_only"}

	tests := []struct {
		name       string
		directory  StudentDirectory
		wantStatus int
		wantCode   string
	}{
		{
			name:      "accepts an active student on the unit campus",
			directory: &fakeStudentDirectory{user: studentUser(42, campusID, "student", "active", "male")},
		},
		{
			name:       "rejects a non-student role",
			directory:  &fakeStudentDirectory{user: studentUser(42, campusID, "admin", "active", "male")},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "invalid_student_role",
		},
		{
			name:       "rejects a suspended student",
			directory:  &fakeStudentDirectory{user: studentUser(42, campusID, "student", "suspended", "male")},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "inactive_student",
		},
		{
			name:       "rejects a student from another campus",
			directory:  &fakeStudentDirectory{user: studentUser(42, 2, "student", "active", "male")},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "student_campus_mismatch",
		},
		{
			name:       "rejects a student without a campus",
			directory:  &fakeStudentDirectory{user: studentUser(42, 0, "student", "active", "male")},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "student_campus_mismatch",
		},
		{
			name:       "rejects a missing gender",
			directory:  &fakeStudentDirectory{user: studentUser(42, campusID, "student", "active", "")},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "student_gender_missing",
		},
		{
			name:       "rejects a gender policy mismatch",
			directory:  &fakeStudentDirectory{user: studentUser(42, campusID, "student", "active", "female")},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "gender_policy_mismatch",
		},
		{
			name:       "reports an unknown student",
			directory:  &fakeStudentDirectory{err: model.ErrStudentNotFound},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "unknown_student",
		},
		{
			name:       "fails closed when identity is unavailable",
			directory:  &fakeStudentDirectory{err: model.ErrDirectoryUnavailable},
			wantStatus: http.StatusServiceUnavailable,
			wantCode:   "identity_unavailable",
		},
		{
			name:       "fails closed when identity is misconfigured",
			directory:  &fakeStudentDirectory{err: model.ErrDirectoryMisconfigured},
			wantStatus: http.StatusServiceUnavailable,
			wantCode:   "identity_unavailable",
		},
		{
			name:       "fails closed on an unexpected directory error",
			directory:  &fakeStudentDirectory{err: errors.New("boom")},
			wantStatus: http.StatusServiceUnavailable,
			wantCode:   "identity_unavailable",
		},
		{
			name:       "fails closed without a directory",
			directory:  nil,
			wantStatus: http.StatusServiceUnavailable,
			wantCode:   "identity_unavailable",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := &Stays{directory: tc.directory}

			err := svc.validateStudent(context.Background(), unit, 42)

			if tc.wantStatus == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}

			var appErr *model.AppError
			if !errors.As(err, &appErr) {
				t.Fatalf("expected *model.AppError, got %v", err)
			}
			if appErr.Status != tc.wantStatus {
				t.Fatalf("status = %d, want %d", appErr.Status, tc.wantStatus)
			}
			if appErr.Code != tc.wantCode {
				t.Fatalf("code = %q, want %q", appErr.Code, tc.wantCode)
			}
			if appErr.Status == http.StatusUnprocessableEntity && appErr.Field != "studentId" {
				t.Fatalf("field = %q, want studentId", appErr.Field)
			}
		})
	}
}
