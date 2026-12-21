package logger

import (
	"log"
	"log/slog"
	"os"
	"regexp"
)

func CLEFHandlerOptions() *slog.HandlerOptions {
	return &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		switch a.Key {
		case slog.TimeKey:
			a.Key = "@t"
		case slog.LevelKey:
			a.Key = "@l"
		case slog.MessageKey:
			a.Key = "@m"
		}
		if sensitiveLogText.MatchString(a.Key) {
			a.Value = slog.StringValue("[скрыто]")
		} else if a.Value.Kind() == slog.KindString {
			a.Value = slog.StringValue(RedactText(a.Value.String()))
		} else if err, ok := a.Value.Any().(error); ok && err != nil {
			a.Value = slog.StringValue(RedactText(err.Error()))
		}
		return a
	}}
}

func Install(handler slog.Handler, closer func()) (*slog.Logger, func()) {
	logger := slog.New(handler)

	// Добавляем глобальные атрибуты ко всем логам по умолчанию
	if hostname, err := os.Hostname(); err == nil && hostname != "" {
		logger = logger.With("hostname", hostname)
	}
	slog.SetDefault(logger)
	log.SetOutput(slog.NewLogLogger(logger.With("source", "std_log").Handler(), slog.LevelError).Writer())
	log.SetFlags(0)

	return logger, closer
}

var sensitiveLogText = regexp.MustCompile(`(?i)(password|passwd|pwd|access[-_ ]?key|session[-_ ]?id|eyJ[A-Za-z0-9_-]+[.][A-Za-z0-9_-]+[.][A-Za-z0-9_-]+|secret|token|authorization|cookie|credential|api[-_ ]?key|bearer\s|://[^/\s]+@|private key|пароль)`)

// RedactText hides likely secrets before logging and when reading old events.
func RedactText(s string) string {
	if sensitiveLogText.MatchString(s) {
		return "[скрыто]"
	}
	return s
}
