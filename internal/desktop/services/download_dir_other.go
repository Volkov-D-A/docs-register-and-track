//go:build !linux && !windows

package services

import (
	"os"
	"path/filepath"
)

func defaultDownloadDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Downloads"), nil
}
