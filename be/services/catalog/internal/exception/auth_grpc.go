package exception

import (
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	ErrGRPCAuthenticationRequired  = status.Error(codes.Unauthenticated, "authentication required")
	ErrGRPCInvalidCredentials      = status.Error(codes.Unauthenticated, "invalid credentials")
	ErrGRPCImageStorageUnavailable = status.Error(codes.Unavailable, "image storage unavailable")
)
