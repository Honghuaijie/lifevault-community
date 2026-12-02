package auth

import (
	"context"
	"testing"

	httpErrors "lifevault-service/internal/errors"
)

func TestRequireAccountID(t *testing.T) {
	ctx := WithAccountID(context.Background(), 7)
	got, err := RequireAccountID(ctx)
	if err != nil || got != 7 {
		t.Fatalf("got %d, %v", got, err)
	}
}

func TestRequireAccountIDRejectsMissingPrincipal(t *testing.T) {
	got, err := RequireAccountID(context.Background())
	if got != 0 {
		t.Fatalf("RequireAccountID() id = %d, want 0", got)
	}
	se := httpErrors.FromError(err)
	if se == nil {
		t.Fatal("RequireAccountID() error = nil")
	}
	if se.Code != httpErrors.ErrUnauthorized.Code {
		t.Fatalf("error code = %d, want %d", se.Code, httpErrors.ErrUnauthorized.Code)
	}
	if se.HttpCode != httpErrors.ErrUnauthorized.HTTPCode {
		t.Fatalf("http code = %d, want %d", se.HttpCode, httpErrors.ErrUnauthorized.HTTPCode)
	}
}

func TestRequireAccountIDRejectsNonPositivePrincipal(t *testing.T) {
	cases := []struct {
		name string
		id   int32
	}{
		{name: "zero", id: 0},
		{name: "negative", id: -1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := RequireAccountID(WithAccountID(context.Background(), tc.id))
			if got != 0 {
				t.Fatalf("RequireAccountID() id = %d, want 0", got)
			}
			se := httpErrors.FromError(err)
			if se == nil {
				t.Fatal("RequireAccountID() error = nil")
			}
			if se.Code != httpErrors.ErrUnauthorized.Code {
				t.Fatalf("error code = %d, want %d", se.Code, httpErrors.ErrUnauthorized.Code)
			}
			if se.HttpCode != httpErrors.ErrUnauthorized.HTTPCode {
				t.Fatalf("http code = %d, want %d", se.HttpCode, httpErrors.ErrUnauthorized.HTTPCode)
			}
		})
	}
}
