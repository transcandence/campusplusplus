// Package client provides functionality for client.
package client

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/transcandence/campusplusplus/platform/go/gen/identity/v1"
	"github.com/transcandence/campusplusplus/platform/go/grpcx"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

type Identity struct {
	conn    *grpc.ClientConn
	client  identityv1.InternalIdentityServiceClient
	timeout time.Duration
}

func NewIdentity(addr, token string, timeout time.Duration) (*Identity, error) {
	conn, err := grpcx.NewClient(addr, token)
	if err != nil {
		return nil, err
	}
	return &Identity{
		conn:    conn,
		client:  identityv1.NewInternalIdentityServiceClient(conn),
		timeout: timeout,
	}, nil
}

func (c *Identity) Close() error { return c.conn.Close() }

func (c *Identity) Lookup(ctx context.Context, userID int64) (*model.DirectoryUser, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.client.GetUser(ctx, &identityv1.GetUserRequest{UserId: userID})
	if err != nil {
		switch status.Code(err) {
		case codes.NotFound, codes.InvalidArgument:
			return nil, model.ErrStudentNotFound
		case codes.Unauthenticated, codes.PermissionDenied:
			return nil, model.ErrDirectoryMisconfigured
		case codes.Unavailable, codes.DeadlineExceeded:
			return nil, model.ErrDirectoryUnavailable
		default:
			return nil, fmt.Errorf("identity get user %d: %w", userID, err)
		}
	}
	if resp.GetId() == 0 {
		return nil, model.ErrStudentNotFound
	}
	return &model.DirectoryUser{
		ID:               resp.GetId(),
		Gender:           resp.GetGender(),
		CampusID:         resp.GetCampusId(),
		Role:             resp.GetRole(),
		WorkerRole:       resp.GetWorkerRole(),
		Status:           resp.GetStatus(),
		Deleted:          resp.GetDeleted(),
		PartnerCompanyID: resp.PartnerCompanyId,
	}, nil
}

func (c *Identity) LookupByEmail(ctx context.Context, email string) (*model.DirectoryUserProfile, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.client.LookupUserByEmail(ctx, &identityv1.LookupUserByEmailRequest{Email: email})
	if err != nil {
		switch status.Code(err) {
		case codes.NotFound, codes.InvalidArgument:
			return nil, model.ErrStudentNotFound
		case codes.Unauthenticated, codes.PermissionDenied:
			return nil, model.ErrDirectoryMisconfigured
		case codes.Unavailable, codes.DeadlineExceeded:
			return nil, model.ErrDirectoryUnavailable
		default:
			return nil, fmt.Errorf("identity lookup user by email: %w", err)
		}
	}
	if resp.GetId() == 0 {
		return nil, model.ErrStudentNotFound
	}
	return &model.DirectoryUserProfile{
		ID:         resp.GetId(),
		Email:      resp.GetEmail(),
		FirstName:  resp.GetFirstName(),
		LastName:   resp.GetLastName(),
		Role:       resp.GetRole(),
		WorkerRole: resp.GetWorkerRole(),
		CampusID:   resp.GetCampusId(),
		Status:     resp.GetStatus(),
		Gender:     resp.GetGender(),
	}, nil
}

func (c *Identity) CountHousekeeperOperators(ctx context.Context, campusID int64) (int, error) {
	if campusID <= 0 {
		return 0, fmt.Errorf("campus id is required")
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.client.CountActiveHousekeeperOperators(ctx, &identityv1.CountActiveHousekeeperOperatorsRequest{CampusId: campusID})
	if err != nil {
		switch status.Code(err) {
		case codes.Unauthenticated, codes.PermissionDenied:
			return 0, model.ErrDirectoryMisconfigured
		case codes.Unavailable, codes.DeadlineExceeded:
			return 0, model.ErrDirectoryUnavailable
		default:
			return 0, fmt.Errorf("identity count housekeeper operators: %w", err)
		}
	}
	return int(resp.GetCount()), nil
}

func (c *Identity) ListHousekeeperSupervisors(ctx context.Context, campusID int64) ([]int64, error) {
	if campusID <= 0 {
		return nil, fmt.Errorf("campus id is required")
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.client.ListActiveHousekeeperSupervisors(ctx, &identityv1.ListActiveHousekeeperSupervisorsRequest{CampusId: campusID})
	if err != nil {
		switch status.Code(err) {
		case codes.Unauthenticated, codes.PermissionDenied:
			return nil, model.ErrDirectoryMisconfigured
		case codes.Unavailable, codes.DeadlineExceeded:
			return nil, model.ErrDirectoryUnavailable
		default:
			return nil, fmt.Errorf("identity list housekeeper supervisors: %w", err)
		}
	}
	return resp.GetUserIds(), nil
}

func (c *Identity) Gender(ctx context.Context, studentID int64) (string, error) {
	user, err := c.Lookup(ctx, studentID)
	if err != nil {
		return "", err
	}
	return user.Gender, nil
}
