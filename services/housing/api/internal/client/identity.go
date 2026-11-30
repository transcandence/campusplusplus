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

// Gender satisfies service.StudentDirectory.
func (c *Identity) Gender(ctx context.Context, studentID int64) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.client.GetStudent(ctx, &identityv1.GetStudentRequest{StudentId: studentID})
	if err != nil {
		switch status.Code(err) {
		case codes.NotFound, codes.InvalidArgument:
			return "", model.ErrStudentNotFound
		case codes.Unauthenticated, codes.PermissionDenied:
			// The shared token is wrong or missing: our configuration, not an outage.
			return "", model.ErrDirectoryMisconfigured
		case codes.Unavailable, codes.DeadlineExceeded:
			return "", model.ErrDirectoryUnavailable
		default:
			return "", fmt.Errorf("identity get student %d: %w", studentID, err)
		}
	}
	return resp.GetGender(), nil
}
