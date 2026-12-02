package biz

import (
	"context"

	"github.com/google/wire"
)

// ProviderSet is biz providers.
var ProviderSet = wire.NewSet(
	NewAccountUsecase,
	NewAuthOptions,
	NewAuthUsecase,
	NewEventUsecaseWithCovers,
	NewMediaUsecase,
	NewPlanUsecaseWithCovers,
	wire.Bind(new(ActiveAccountChecker), new(*AuthUsecase)),
)

type Transaction interface {
	ExecTx(context.Context, func(ctx context.Context) error) error
}
