// Package log configures the process-wide structured logger (log/slog).
package log

import (
	"log/slog"
	"os"
	"strings"
)

// New returns a JSON logger tagged with service and sets it as slog's default.
// level is one of debug, info, warn, error (default info).
func New(service, level string) *slog.Logger {
	var lv slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lv = slog.LevelDebug
	case "warn":
		lv = slog.LevelWarn
	case "error":
		lv = slog.LevelError
	default:
		lv = slog.LevelInfo
	}
	l := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lv})).With("service", service)
	slog.SetDefault(l)
	return l
}
