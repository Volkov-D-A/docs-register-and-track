package services

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
)

func TestParseEmbeddedCurrentRelease(t *testing.T) {
	source := []byte(`version: 1.1.0
releasedAt: 2026-03-29
changes:
  - title: Новый блок
    description: Первая строка.
  - title: Исправление
    description: Короткое описание.
`)

	release, err := parseEmbeddedCurrentRelease(source)
	if err != nil {
		t.Fatalf("parseEmbeddedCurrentRelease() error = %v", err)
	}

	if release.Version != "1.1.0" {
		t.Fatalf("expected version 1.1.0, got %s", release.Version)
	}

	if len(release.Changes) != 2 {
		t.Fatalf("expected 2 changes, got %d", len(release.Changes))
	}
}

func TestNewReleaseNoteServiceUsesUserConfigDir(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configDir)
	t.Setenv("AppData", configDir)

	service, err := NewReleaseNoteService([]byte(`version: 1.2.0
releasedAt: 2026-04-01
changes:
  - title: Новое
    description: Описание.
`))
	if err != nil {
		t.Fatalf("NewReleaseNoteService() error = %v", err)
	}

	if service.currentRelease.Version != "1.2.0" {
		t.Fatalf("expected version 1.2.0, got %s", service.currentRelease.Version)
	}

	expectedPath := filepath.Join(configDir, "docflow", "state.json")
	if service.statePath != expectedPath {
		t.Fatalf("expected state path %s, got %s", expectedPath, service.statePath)
	}
}

func TestParseEmbeddedCurrentReleaseErrors(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{
			name: "invalid yaml",
			source: `version:
  - broken
`,
		},
		{
			name: "missing version",
			source: `releasedAt: 2026-03-29
changes:
  - title: Новое
    description: Описание.
`,
		},
		{
			name: "missing changes",
			source: `version: 1.1.0
releasedAt: 2026-03-29
`,
		},
		{
			name: "invalid release date",
			source: `version: 1.1.0
releasedAt: 29.03.2026
changes:
  - title: Новое
    description: Описание.
`,
		},
		{
			name: "empty change title",
			source: `version: 1.1.0
releasedAt: 2026-03-29
changes:
  - title: " "
    description: Описание.
`,
		},
		{
			name: "empty change description",
			source: `version: 1.1.0
releasedAt: 2026-03-29
changes:
  - title: Новое
    description: " "
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := parseEmbeddedCurrentRelease([]byte(tt.source)); err == nil {
				t.Fatal("expected parse error")
			}
		})
	}
}

func TestMarkCurrentViewedAndGetCurrent(t *testing.T) {
	service := &ReleaseNoteService{
		currentRelease: mustParseRelease(t, []byte(`version: 1.1.0
releasedAt: 2026-03-29
changes:
  - title: Новый блок
    description: Описание.
`)),
		statePath: filepath.Join(t.TempDir(), "docflow", "state.json"),
	}

	current, err := service.GetCurrent()
	if err != nil {
		t.Fatalf("GetCurrent() error = %v", err)
	}
	if current.IsViewed {
		t.Fatal("expected release to be unviewed before state save")
	}

	if err := service.MarkCurrentViewed(); err != nil {
		t.Fatalf("MarkCurrentViewed() error = %v", err)
	}

	restarted := &ReleaseNoteService{currentRelease: service.currentRelease, statePath: service.statePath}
	current, err = restarted.GetCurrent()
	if err != nil {
		t.Fatalf("GetCurrent() after save error = %v", err)
	}
	if !current.IsViewed {
		t.Fatal("expected release to be viewed after state save")
	}

	if _, err := os.Stat(service.statePath); err != nil {
		t.Fatalf("expected state file to be created: %v", err)
	}
	another := service.currentRelease
	another.Version = "1.2.0"
	newService := &ReleaseNoteService{currentRelease: another, statePath: service.statePath}
	current, err = newService.GetCurrent()
	if err != nil || current.IsViewed {
		t.Fatalf("another version should be unviewed: %+v, err=%v", current, err)
	}

}

func TestReleaseNoteServiceStateErrors(t *testing.T) {
	t.Run("get current returns read error", func(t *testing.T) {
		statePath := filepath.Join(t.TempDir(), "state-dir")
		if err := os.MkdirAll(statePath, 0755); err != nil {
			t.Fatalf("MkdirAll() error = %v", err)
		}
		service := &ReleaseNoteService{
			currentRelease: mustParseRelease(t, []byte(`version: 1.1.0
releasedAt: 2026-03-29
changes:
  - title: Новый блок
    description: Описание.
`)),
			statePath: statePath,
		}

		current, err := service.GetCurrent()

		if err == nil {
			t.Fatal("expected read error")
		}
		if current != nil {
			t.Fatalf("expected nil current on read error, got %#v", current)
		}
	})

	t.Run("invalid state json is ignored", func(t *testing.T) {
		statePath := filepath.Join(t.TempDir(), "docflow", "state.json")
		if err := os.MkdirAll(filepath.Dir(statePath), 0755); err != nil {
			t.Fatalf("MkdirAll() error = %v", err)
		}
		if err := os.WriteFile(statePath, []byte("{invalid"), 0600); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}
		service := &ReleaseNoteService{
			currentRelease: mustParseRelease(t, []byte(`version: 1.1.0
releasedAt: 2026-03-29
changes:
  - title: Новый блок
    description: Описание.
`)),
			statePath: statePath,
		}

		current, err := service.GetCurrent()

		if err != nil {
			t.Fatalf("GetCurrent() error = %v", err)
		}
		if current.IsViewed {
			t.Fatal("expected invalid state to be ignored")
		}
	})

	t.Run("mark viewed returns mkdir error", func(t *testing.T) {
		tempDir := t.TempDir()
		blockingFile := filepath.Join(tempDir, "docflow")
		if err := os.WriteFile(blockingFile, []byte("not a directory"), 0600); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}
		service := &ReleaseNoteService{
			currentRelease: mustParseRelease(t, []byte(`version: 1.1.0
releasedAt: 2026-03-29
changes:
  - title: Новый блок
    description: Описание.
`)),
			statePath: filepath.Join(blockingFile, "state.json"),
		}

		if err := service.MarkCurrentViewed(); err == nil {
			t.Fatal("expected save error")
		}
	})
}

func mustParseRelease(t *testing.T, source []byte) models.ReleaseNote {
	t.Helper()

	release, err := parseEmbeddedCurrentRelease(source)
	if err != nil {
		t.Fatalf("parseEmbeddedCurrentRelease() error = %v", err)
	}

	return release
}
