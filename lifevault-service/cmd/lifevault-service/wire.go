//go:build wireinject
// +build wireinject

package main

import (
	"lifevault-service/internal/biz"
	"lifevault-service/internal/conf"
	"lifevault-service/internal/data"
	"lifevault-service/internal/server"
	"lifevault-service/internal/service"
	cosstorage "lifevault-service/internal/storage/cos"

	"github.com/go-kratos/kratos/v2"
	"github.com/go-kratos/kratos/v2/log"
	"github.com/google/wire"
)

func wireApp(*conf.Server, *conf.Data, *conf.Auth, *conf.Storage, log.Logger) (*kratos.App, func(), error) {
	panic(wire.Build(
		server.ProviderSet,
		data.ProviderSet,
		biz.ProviderSet,
		service.ProviderSet,
		cosstorage.NewCOSStorage,
		newApp,
	))
}
