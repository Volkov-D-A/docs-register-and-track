package logging

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestWailsAdapterNoopMethods(t *testing.T) {
	out := captureWailsLog(t)
	adapter := NewWailsAdapter()
	if adapter == nil {
		t.Fatal("expected adapter")
	}

	adapter.Print("print")
	adapter.Trace("trace")
	adapter.Debug("debug")
	adapter.Info("info")
	adapter.Warning("warning")

	if out.Len() != 0 {
		t.Fatalf("unexpected log output: %s", out.String())
	}
}

func TestWailsAdapterErrorLogsMessage(t *testing.T) {
	out := captureWailsLog(t)

	NewWailsAdapter().Error("wails error")

	logLine := out.String()
	if !strings.Contains(logLine, `"msg":"wails error"`) {
		t.Fatalf("log line does not contain wails error message: %s", logLine)
	}
}

func captureWailsLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var out bytes.Buffer
	previous := slog.Default()
	t.Cleanup(func() {
		slog.SetDefault(previous)
	})
	slog.SetDefault(slog.New(slog.NewJSONHandler(&out, nil)))
	return &out
}
