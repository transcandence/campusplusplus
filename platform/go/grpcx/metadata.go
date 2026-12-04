// Package grpcx provides functionality for grpcx.
package grpcx

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc/metadata"
)

const RequestIDKey = "x-request-id"

func WithRequestID(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	return metadata.AppendToOutgoingContext(ctx, RequestIDKey, id)
}

func RequestIDFrom(ctx context.Context) string {
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if vals := md.Get(RequestIDKey); len(vals) > 0 && vals[0] != "" {
			if _, err := uuid.Parse(vals[0]); err == nil {
				return vals[0]
			}
		}
	}
	return uuid.NewString()
}
