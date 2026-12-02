package service

import (
	"context"
	httpErrors "lifevault-service/internal/errors"
	"lifevault-service/internal/paging"
)

func withListPage(ctx context.Context, size int32, token string) (context.Context, error) {
	pageCtx, err := paging.With(ctx, size, token)
	if err != nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidParam)
	}
	return pageCtx, nil
}
