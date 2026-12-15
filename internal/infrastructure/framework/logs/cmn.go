package logs

import (
	"context"

	"gofr.dev/pkg/gofr/logging"
)

// logger 持有 GoFr 的原生 logger 实例
var logger logging.Logger

// Init 在 gofr.New() 之后调用一次，注入 app.Logger()
func Init(l logging.Logger) {
	logger = l
}

func Get() logging.Logger {
	return get()
}

// 兜底：若未初始化则使用 GoFr 默认 INFO 级别 logger
func get() logging.Logger {
	if logger == nil {
		logger = logging.NewLogger(logging.INFO)
	}
	return logger
}

// ctx 系列：自动从 context 提取 traceID 注入日志（GoFr handler 内使用）

func DebugCtx(ctx context.Context, v ...any) {
	logging.NewContextLogger(ctx, get()).Debug(v...)
}

func InfoCtx(ctx context.Context, v ...any) {
	logging.NewContextLogger(ctx, get()).Info(v...)
}

func WarnCtx(ctx context.Context, v ...any) {
	logging.NewContextLogger(ctx, get()).Warn(v...)
}

func ErrorCtx(ctx context.Context, v ...any) {
	logging.NewContextLogger(ctx, get()).Error(v...)
}

// 无 context 系列：用于启动期、后台任务等不在请求链路内的场景

func Debugf(format string, v ...any) {
	get().Debugf(format, v...)
}

func Infof(format string, v ...any) {
	get().Infof(format, v...)
}

func Warnf(format string, v ...any) {
	get().Warnf(format, v...)
}

func Errorf(format string, v ...any) {
	get().Errorf(format, v...)
}
