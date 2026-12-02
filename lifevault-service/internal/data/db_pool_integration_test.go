package data

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"testing"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	mysqlDriver "github.com/go-sql-driver/mysql"
	"google.golang.org/protobuf/types/known/durationpb"
	"lifevault-service/internal/conf"
)

func TestNewDBConfiguresAndClosesPoolMySQL(t *testing.T) {
	adminUser := os.Getenv("TEST_DB_MIGRATION_ADMIN_USER")
	adminPassword := os.Getenv("TEST_DB_MIGRATION_ADMIN_PASSWORD")
	if os.Getenv("TEST_DB_DRIVER") != "mysql" || os.Getenv("TEST_DB_HOST") == "" || adminUser == "" || adminPassword == "" {
		t.Skip("MySQL migration admin credentials required for isolated pool test")
	}
	adminConfig := mysqlDriver.NewConfig()
	adminConfig.User, adminConfig.Passwd, adminConfig.Net = adminUser, adminPassword, "tcp"
	adminConfig.Addr = os.Getenv("TEST_DB_HOST") + ":" + os.Getenv("TEST_DB_PORT")
	adminDB, err := sql.Open("mysql", adminConfig.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer adminDB.Close()
	databaseName := fmt.Sprintf("test_pool_%d", time.Now().UnixNano())
	if _, err := adminDB.Exec("CREATE DATABASE `" + databaseName + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := adminDB.Exec("DROP DATABASE `" + databaseName + "`"); err != nil {
			t.Errorf("drop isolated test database: %v", err)
		}
	}()
	cfg := &conf.Data{Database: &conf.Data_Database{Driver: "mysql", Host: os.Getenv("TEST_DB_HOST"), Port: os.Getenv("TEST_DB_PORT"), Username: adminUser, Password: adminPassword, Database: databaseName, Charset: "utf8mb4", ParseTime: true, Loc: "UTC", MaxOpenConns: 2, MaxIdleConns: 1, ConnMaxLifetime: durationpb.New(time.Minute), ConnMaxIdleTime: durationpb.New(30 * time.Second), ConnectTimeout: durationpb.New(2 * time.Second), ReadTimeout: durationpb.New(2 * time.Second), WriteTimeout: durationpb.New(2 * time.Second)}}
	db, err := NewDB(cfg)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if got := sqlDB.Stats().MaxOpenConnections; got != 2 {
		t.Fatalf("max open=%d", got)
	}
	_, cleanup, err := NewData(cfg, log.NewStdLogger(io.Discard), db)
	if err != nil {
		t.Fatal(err)
	}
	cleanup()
	if err := sqlDB.PingContext(context.Background()); err == nil {
		t.Fatal("closed pool still pings")
	}
}
