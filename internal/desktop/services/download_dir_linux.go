package services

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

func defaultDownloadDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	config := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(config) {
		config = filepath.Join(home, ".config")
	}
	if file, err := os.Open(filepath.Join(config, "user-dirs.dirs")); err == nil {
		defer file.Close()
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			value, found := strings.CutPrefix(strings.TrimSpace(scanner.Text()), "XDG_DOWNLOAD_DIR=")
			if found {
				value = strings.TrimSpace(value)
				if len(value) < 2 || value[0] != '"' || value[len(value)-1] != '"' {
					continue
				}
				path := value[1 : len(value)-1]
				unescape := strings.NewReplacer(`\\`, `\`, `\"`, `"`, `\$`, `$`, "\\`", "`")
				if path == "$HOME" || strings.HasPrefix(path, "$HOME/") {
					return home + unescape.Replace(strings.TrimPrefix(path, "$HOME")), nil
				}
				if filepath.IsAbs(path) {
					return unescape.Replace(path), nil
				}
			}
		}
	}
	return filepath.Join(home, "Downloads"), nil
}
