package server

import (
	"io"
	"testing"

	"github.com/go-kratos/kratos/v2/log"
)

func TestGRPCServerDoesNotRegisterRemovedUserOrCookieOnlyAuth(t *testing.T) {
	logger := log.NewStdLogger(io.Discard)

	srv := NewGRPCServer(nil, logger)
	services := srv.GetServiceInfo()

	if _, ok := services["user.v1.User"]; ok {
		t.Fatalf("user.v1.User must be removed from gRPC registration, got services %#v", services)
	}
	if _, ok := services["auth.v1.Auth"]; ok {
		t.Fatalf("auth.v1.Auth must not be registered until gRPC credential contract exists")
	}
}
