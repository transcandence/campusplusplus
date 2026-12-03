package repository

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

func TestMapStayWriteErrorStudentStayOverlap(t *testing.T) {
	err := &pgconn.PgError{
		Code:           "23P01",
		ConstraintName: "ex_student_stay_overlap",
	}

	got := mapStayWriteError(err)
	if !errors.Is(got, model.ErrStudentStayOverlap) {
		t.Fatalf("got %v, want ErrStudentStayOverlap", got)
	}
}

func TestMapStayWriteErrorDuplicateActiveStay(t *testing.T) {
	err := &pgconn.PgError{
		Code:           "23505",
		ConstraintName: "uq_student_active_stay",
	}

	got := mapStayWriteError(err)
	if !errors.Is(got, model.ErrDuplicateActiveStay) {
		t.Fatalf("got %v, want ErrDuplicateActiveStay", got)
	}
}
