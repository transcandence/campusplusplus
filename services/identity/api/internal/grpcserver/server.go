// Package grpcserver provides functionality for grpcserver.
package grpcserver

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/transcandence/campusplusplus/platform/go/gen/identity/v1"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/model"
)

type StudentReader interface {
	FindByID(ctx context.Context, id int64) (*model.User, error)
	FindByEmailForLookup(ctx context.Context, email string) (*model.User, error)
}

type Server struct {
	identityv1.UnimplementedInternalIdentityServiceServer

	students StudentReader
	log      *slog.Logger
}

func New(students StudentReader, log *slog.Logger) *Server {
	return &Server{students: students, log: log}
}

func (s *Server) GetStudent(ctx context.Context, req *identityv1.GetStudentRequest) (*identityv1.GetStudentResponse, error) {
	if req.GetStudentId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "student_id is required")
	}

	u, err := s.students.FindByID(ctx, req.GetStudentId())
	if err != nil {
		if errors.Is(err, model.ErrUserNotFound) {
			return nil, status.Error(codes.NotFound, "student not found")
		}
		s.log.Error("grpc get student", "student_id", req.GetStudentId(), "error", err)
		return nil, status.Error(codes.Internal, "lookup failed")
	}

	return &identityv1.GetStudentResponse{
		Id:         u.ID,
		Gender:     deref(u.Gender),
		CampusId:   u.CampusID,
		Role:       string(u.Role),
		WorkerRole: workerRole(u),
		Status:     string(u.Status),
		Deleted:    u.DeletedAt != nil,
	}, nil
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (s *Server) LookupUserByEmail(ctx context.Context, req *identityv1.LookupUserByEmailRequest) (*identityv1.LookupUserByEmailResponse, error) {
	email := strings.TrimSpace(req.GetEmail())
	if email == "" {
		return nil, status.Error(codes.InvalidArgument, "email is required")
	}

	u, err := s.students.FindByEmailForLookup(ctx, email)
	if err != nil {
		if errors.Is(err, model.ErrUserNotFound) {
			return nil, status.Error(codes.NotFound, "user not found")
		}
		s.log.Error("grpc lookup user by email", "error", err)
		return nil, status.Error(codes.Internal, "lookup failed")
	}

	return &identityv1.LookupUserByEmailResponse{
		Id:         u.ID,
		Email:      deref(u.Email),
		FirstName:  u.FirstName,
		LastName:   u.LastName,
		Role:       string(u.Role),
		CampusId:   u.CampusID,
		Status:     string(u.Status),
		Gender:     deref(u.Gender),
		WorkerRole: workerRole(u),
	}, nil
}

func workerRole(u *model.User) string {
	if u.WorkerRole == nil {
		return ""
	}
	return string(*u.WorkerRole)
}
