package tools

import (
	"os"
	"strings"
	"testing"
)

func TestReleaseGateRequiresPostgreSQLIntegration(t *testing.T) {
	script, err := os.ReadFile("release-gate.sh")
	if err != nil {
		t.Fatalf("read release gate: %v", err)
	}
	content := string(script)
	goTest := strings.Index(content, `run_step "go-test"`)
	integration := strings.Index(content, `run_step "integration-test" "PostgreSQL integration" make --no-print-directory integration-test`)
	install := strings.Index(content, `run_step "frontend-ci"`)
	build := strings.Index(content, `run_step "frontend-build"`)
	if !(0 <= install && install < build && build < goTest && goTest < integration) {
		t.Fatalf("clean checkout requires npm ci and frontend build before Go tests and PostgreSQL integration, got %d %d %d %d", install, build, goTest, integration)
	}
}
