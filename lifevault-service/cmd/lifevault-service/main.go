package main

import (
	"flag"
	"os"
	"time"

	"lifevault-service/internal/bootstrap"
	"lifevault-service/internal/configenv"
	"lifevault-service/internal/logger"

	"github.com/go-kratos/kratos/v2"
	"github.com/go-kratos/kratos/v2/log"
	"github.com/go-kratos/kratos/v2/transport/grpc"
	"github.com/go-kratos/kratos/v2/transport/http"

	_ "go.uber.org/automaxprocs"
)

var (
	Name     = "lifevault-service"
	Version  = "v0.1.0"
	flagconf string
	curEnv   string
	id, _    = os.Hostname()
)

func init() {
	flag.StringVar(&flagconf, "conf", "../../configs", "config path")
	flag.StringVar(&curEnv, "env", "local", "config env, eg: local")
}

func main() {
	if err := setTimeZone("Asia/Shanghai"); err != nil {
		log.Fatalf("failed to set time zone: %v", err)
	}

	flag.Parse()
	bc, cleanup, err := bootstrap.Load(flagconf, curEnv)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}
	defer cleanup()
	if err := configenv.ValidateDatabase(bc.Data); err != nil {
		log.Fatalf("invalid database config: %v", err)
	}
	if err := configenv.ValidateAuth(bc.Auth); err != nil {
		log.Fatalf("invalid auth config: %v", err)
	}
	if err := configenv.ValidateCOS(bc.Storage); err != nil {
		log.Fatalf("invalid cos config: %v", err)
	}

	appLogger := logger.NewLogger(Name, bc.Logging)
	app, cleanup, err := wireApp(bc.Server, bc.Data, bc.Auth, bc.Storage, appLogger)
	if err != nil {
		log.Fatalf("failed to init app: %v", err)
	}
	defer cleanup()
	if err := app.Run(); err != nil {
		log.Fatalf("failed to run app: %v", err)
	}
}

func setTimeZone(tz string) error {
	location, err := time.LoadLocation(tz)
	if err != nil {
		return err
	}
	time.Local = location
	return nil
}

func newApp(logger log.Logger, gs *grpc.Server, hs *http.Server) *kratos.App {
	return kratos.New(
		kratos.ID(id),
		kratos.Name(Name),
		kratos.Version(Version),
		kratos.Metadata(map[string]string{}),
		kratos.Logger(logger),
		kratos.Server(gs, hs),
	)
}
