package grpcx

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

// ClientAuth attaches the internal token to every call. Service-to-service
// calls authenticate as the service, not as the end user.
func ClientAuth(token string) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, inv grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
		return inv(ctx, method, req, reply, cc, opts...)
	}
}

// NewClient opens a lazy connection: the process boots even when the dependency
// is down, and calls fail with Unavailable instead of blocking startup.
//
// Correlation ids travel through metadata attached by WithRequestID on the
// inbound request context, so no separate client interceptor is needed.
func NewClient(addr, token string) (*grpc.ClientConn, error) {
	return grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithChainUnaryInterceptor(ClientAuth(token)),
	)
}
