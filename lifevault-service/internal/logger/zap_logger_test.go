package logger

import (
	"testing"

	"github.com/go-kratos/kratos/v2/log"
	"go.uber.org/zap"
)

func TestZapLoggerHandlesUnpairedKeyValues(t *testing.T) {
	l := &zapLogger{logger: zap.NewNop()}

	if err := l.Log(log.LevelError, "operation", "run_once", "unpaired"); err != nil {
		t.Fatalf("Log() error = %v", err)
	}
}
