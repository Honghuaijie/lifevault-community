package auth

import (
	"context"

	httpErrors "lifevault-service/internal/errors"
)

type principalContextKey struct{}

func WithAccountID(ctx context.Context, id int32) context.Context {
	return context.WithValue(ctx, principalContextKey{}, id)
}

func RequireAccountID(ctx context.Context) (int32, error) {
	accountID, ok := ctx.Value(principalContextKey{}).(int32)
	if !ok || accountID <= 0 {
		return 0, httpErrors.E(httpErrors.ErrUnauthorized)
	}
	return accountID, nil
}
