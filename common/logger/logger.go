package logger

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/newsunlab86/yunshe/common"
)

type LogLevel int

const (
	initLevel = iota
	LevelDebug
	LevelInfo
	LevelWarn
	LevelError
	LevelFatal
)

var CurrentLogLevel LogLevel = LevelInfo

var levelStrings = map[LogLevel]string{
	LevelDebug: "DEBUG",
	LevelInfo:  "INFO",
	LevelWarn:  "WARN",
	LevelError: "ERROR",
	LevelFatal: "FATAL",
}
var Logger = new(LoggerInfo)

type LoggerInfo struct {
	logger *log.Logger
}

func NewLoggerInfo() *LoggerInfo {
	logger := log.New(os.Stdout, "", log.LstdFlags|log.Lshortfile)
	return &LoggerInfo{
		logger: logger,
	}
}

func (l *LoggerInfo) extractContextInfo(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	traceID, ok := ctx.Value("traceID").(string)
	if !ok || traceID == "" {
		return ""
	}
	return fmt.Sprintf("[traceID:%s]", traceID)
}

func (l *LoggerInfo) formatFields(fields ...interface{}) string {
	if len(fields) == 0 {
		return ""
	}
	var fieldStr string
	for i := 0; i < len(fields); i += 2 {
		key := fields[i]
		val := "nil"
		if i+1 < len(fields) {
			val = fmt.Sprintf("%v", fields[i+1])
		}
		fieldStr += fmt.Sprintf(" %s=%v", key, val)
	}
	return fieldStr
}

func (l *LoggerInfo) log(level LogLevel, ctx context.Context, message string, fields ...interface{}) {
	if level < CurrentLogLevel {
		return
	}
	ctxInfo := l.extractContextInfo(ctx)
	fieldStr := l.formatFields(fields...)
	levelStr := levelStrings[level]
	logContent := fmt.Sprintf("[%s]: %s %s%s", levelStr, message, ctxInfo, fieldStr)
	if l.logger != nil {
		l.logger.Println(logContent)
	} else {
		log.Println(logContent)
	}
}

func (l *LoggerInfo) Debug(ctx context.Context, msg string, fields ...interface{}) {
	l.log(LevelDebug, ctx, msg, fields...)
}

func (l *LoggerInfo) Info(ctx context.Context, msg string, fields ...interface{}) {
	l.log(LevelInfo, ctx, msg, fields...)
}

func (l *LoggerInfo) Warn(ctx context.Context, msg string, fields ...interface{}) {
	l.log(LevelWarn, ctx, msg, fields...)
}

func (l *LoggerInfo) Error(ctx context.Context, msg string, fields ...interface{}) {
	l.log(LevelError, ctx, msg, fields...)
}

func (l *LoggerInfo) Fatal(ctx context.Context, msg string, fields ...interface{}) {
	l.log(LevelFatal, ctx, msg, fields...)
}

func (l *LoggerInfo) Output(level int, logStr string) error {
	return nil
}

// Debugf debug log
func (l *LoggerInfo) Debugf(format string, args ...interface{}) {
	l.log(LevelDebug, context.Background(), format, args...)
}

// Infof info log
func (l *LoggerInfo) Infof(format string, args ...interface{}) {
	l.log(LevelInfo, context.Background(), format, args...)
}

// Warningf log
func (l *LoggerInfo) Warningf(format string, args ...interface{}) {
	l.log(LevelWarn, context.Background(), format, args...)
}

// Errorf error log
func (l *LoggerInfo) Errorf(format string, args ...interface{}) {
	l.log(LevelError, context.Background(), format, args...)
}

// Fatalf fatal log
func (l *LoggerInfo) Fatalf(format string, args ...interface{}) {
	l.log(LevelFatal, context.Background(), format, args...)
}

func Debug(msg string, fields ...interface{}) {
	Logger.Debugf(msg, fields...)
}

// Info info log
func Info(msg string, fields ...interface{}) {
	Logger.Infof(msg, fields...)
}

// Warn log
func Warn(msg string, fields ...interface{}) {
	Logger.Warningf(msg, fields...)
}

// Error error log
func Error(msg string, fields ...interface{}) {
	Logger.Errorf(msg, fields...)
}

// Fatal fatal log
func Fatal(msg string, fields ...interface{}) {
	Logger.Fatalf(msg, fields...)
}

func DebugCtx(ctx context.Context, msg string, fields ...interface{}) {
	botName, logId := GetBotNameAndLogId(ctx)
	fields = append(fields, "bot_name", botName, "log_id", logId)
	Logger.Debug(ctx, msg, fields...)
}

// InfoCtx info log
func InfoCtx(ctx context.Context, msg string, fields ...interface{}) {
	botName, logId := GetBotNameAndLogId(ctx)
	fields = append(fields, "bot_name", botName, "log_id", logId)
	Logger.Info(ctx, msg, fields...)
}

// WarnCtx log
func WarnCtx(ctx context.Context, msg string, fields ...interface{}) {
	botName, logId := GetBotNameAndLogId(ctx)
	fields = append(fields, "bot_name", botName, "log_id", logId)
	Logger.Warn(ctx, msg, fields...)
}

// ErrorCtx error log
func ErrorCtx(ctx context.Context, msg string, fields ...interface{}) {
	botName, logId := GetBotNameAndLogId(ctx)
	fields = append(fields, "bot_name", botName, "log_id", logId)
	Logger.Error(ctx, msg, fields...)
}

// FatalCtx fatal log
func FatalCtx(ctx context.Context, msg string, fields ...interface{}) {
	botName, logId := GetBotNameAndLogId(ctx)
	fields = append(fields, "bot_name", botName, "log_id", logId)
	Logger.Fatal(ctx, msg, fields...)
}

func GetBotNameAndLogId(ctx context.Context) (string, string) {
	botName := ""
	if ctx != nil {
		botName, _ = common.CtxGetBotName(ctx)
	}

	logId := ""
	if ctx != nil {
		logId, _ = common.CtxGetLogID(ctx)
	}

	return botName, logId
}
