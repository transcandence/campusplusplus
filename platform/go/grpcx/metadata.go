package grpcx

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc/metadata"
)

const RequestIDKey = "x-request-id"

// WithRequestID attaches the HTTP correlation id to outgoing gRPC metadata so
// one id follows the request from gin through identity and back.
func WithRequestID(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	return metadata.AppendToOutgoingContext(ctx, RequestIDKey, id)
}

// RequestIDFrom reads the correlation id from incoming metadata, generating
// one when the caller omitted it.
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
