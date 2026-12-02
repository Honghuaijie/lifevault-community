package data

import (
	"context"
	"time"

	"lifevault-service/internal/biz"
	"lifevault-service/internal/conf"
	"lifevault-service/internal/data/migrations"
	httpErrors "lifevault-service/internal/errors"

	"github.com/go-kratos/kratos/v2/log"
	gomysql "github.com/go-sql-driver/mysql"
	"github.com/google/wire"
	"google.golang.org/protobuf/types/known/durationpb"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// ProviderSet is data providers.
var ProviderSet = wire.NewSet(
	NewData,
	NewCoverRepo,
	NewDB,
	NewTransaction,
	NewAccountRepo,
	NewSessionRepo,
	NewPlanRepo,
	NewEventRepo,
	NewMediaUploadSessionRepo,
	NewMediaRepo,
	NewMediaJobRepo,
)

type Data struct {
	log *log.Helper
	db  *gorm.DB
}

func NewData(c *conf.Data, logger log.Logger, db *gorm.DB) (*Data, func(), error) {
	helper := log.NewHelper(logger)
	cleanup := func() {
		sqlDB, err := db.DB()
		if err != nil {
			helper.Errorw("msg", "get sql pool for cleanup failed", "err", err)
			return
		}
		if err := sqlDB.Close(); err != nil {
			helper.Errorw("msg", "close sql pool failed", "err", err)
		}
	}
	return &Data{
		log: helper,
		db:  db,
	}, cleanup, nil
}

func NewDB(c *conf.Data) (*gorm.DB, error) {
	if c == nil || c.Database == nil {
		return nil, httpErrors.EWithMessage(httpErrors.ErrConfigInvalid, "数据库配置不能为空")
	}

	settings := c.Database
	location, err := time.LoadLocation(settings.Loc)
	if err != nil {
		return nil, err
	}
	config := gomysql.NewConfig()
	config.User, config.Passwd, config.Net = settings.Username, settings.Password, "tcp"
	config.Addr, config.DBName = settings.Host+":"+settings.Port, settings.Database
	config.Params = map[string]string{"charset": settings.Charset}
	config.ParseTime, config.Loc = settings.ParseTime, location
	config.Timeout = configuredDuration(settings.ConnectTimeout, 5*time.Second)
	config.ReadTimeout = configuredDuration(settings.ReadTimeout, 30*time.Second)
	config.WriteTimeout = configuredDuration(settings.WriteTimeout, 30*time.Second)
	db, err := gorm.Open(mysql.Open(config.FormatDSN()), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	maxOpen := int(settings.MaxOpenConns)
	if maxOpen <= 0 {
		maxOpen = 10
	}
	maxIdle := int(settings.MaxIdleConns)
	if maxIdle <= 0 {
		maxIdle = 5
	}
	if maxIdle > maxOpen {
		maxIdle = maxOpen
	}
	sqlDB.SetMaxOpenConns(maxOpen)
	sqlDB.SetMaxIdleConns(maxIdle)
	sqlDB.SetConnMaxLifetime(configuredDuration(settings.ConnMaxLifetime, 30*time.Minute))
	sqlDB.SetConnMaxIdleTime(configuredDuration(settings.ConnMaxIdleTime, 5*time.Minute))
	if err := migrations.Apply(context.Background(), db); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return db, nil
}

func configuredDuration(value *durationpb.Duration, fallback time.Duration) time.Duration {
	if value == nil || value.AsDuration() <= 0 {
		return fallback
	}
	return value.AsDuration()
}

type contextTxKey struct{}

func NewTransaction(d *Data) biz.Transaction {
	return d
}

func (d *Data) ExecTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return d.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txCtx := context.WithValue(ctx, contextTxKey{}, tx)
		return fn(txCtx)
	})
}

func (d *Data) DB(ctx context.Context) *gorm.DB {
	tx, ok := ctx.Value(contextTxKey{}).(*gorm.DB)
	if ok {
		return tx
	}
	return d.db
}

func (d *Data) execInTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(contextTxKey{}).(*gorm.DB); ok {
		return fn(ctx)
	}
	return d.ExecTx(ctx, fn)
}
