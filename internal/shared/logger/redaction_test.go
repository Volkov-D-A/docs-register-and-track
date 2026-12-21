package logger

import (
	"bytes"
	"github.com/stretchr/testify/require"
	"log/slog"
	"testing"
)

func TestRedactText(t *testing.T) {
	for _, s := range []string{"pwd=private", "access_key=private", "sessionId=private", "eyJabc.def.private"} {
		var buf bytes.Buffer
		slog.New(slog.NewJSONHandler(&buf, CLEFHandlerOptions())).Info(s, "error", s, "password", "private")
		require.NotContains(t, buf.String(), "private")
		require.Contains(t, buf.String(), "[скрыто]")
	}
}
