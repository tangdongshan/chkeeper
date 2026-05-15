package logger

import (
	"os"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

var L *zap.SugaredLogger
var logFile *os.File

func Init(debug bool) {
	level := zapcore.InfoLevel
	if debug {
		level = zapcore.DebugLevel
	}

	encoderCfg := zap.NewProductionEncoderConfig()
	encoderCfg.TimeKey = "ts"
	encoderCfg.EncodeTime = zapcore.ISO8601TimeEncoder

	// 控制台输出
	consoleCore := zapcore.NewCore(
		zapcore.NewConsoleEncoder(encoderCfg),
		zapcore.AddSync(os.Stdout),
		level,
	)

	// 文件输出（如果 CHK_LOG_FILE 环境变量设置了日志文件路径）
	logPath := os.Getenv("CHK_LOG_FILE")
	if logPath == "" {
		logPath = "chkeeper.log"
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err == nil {
		logFile = f
	}

	var cores []zapcore.Core
	cores = append(cores, consoleCore)
	if logFile != nil {
		fileCore := zapcore.NewCore(
			zapcore.NewConsoleEncoder(encoderCfg),
			zapcore.AddSync(logFile),
			level,
		)
		cores = append(cores, fileCore)
	}

	core := zapcore.NewTee(cores...)
	logger := zap.New(core, zap.AddCaller(), zap.AddStacktrace(zapcore.ErrorLevel))
	L = logger.Sugar()
}

func Close() {
	if logFile != nil {
		logFile.Close()
	}
}

func LogPath() string {
	if logFile != nil {
		return logFile.Name()
	}
	return ""
}

func Info(args ...interface{})                 { L.Info(args...) }
func Infof(template string, args ...interface{}) { L.Infof(template, args...) }
func Error(args ...interface{})                 { L.Error(args...) }
func Errorf(template string, args ...interface{}) { L.Errorf(template, args...) }
func Debug(args ...interface{})                 { L.Debug(args...) }
func Debugf(template string, args ...interface{}) { L.Debugf(template, args...) }
func Warn(args ...interface{})                  { L.Warn(args...) }
func Warnf(template string, args ...interface{})  { L.Warnf(template, args...) }
