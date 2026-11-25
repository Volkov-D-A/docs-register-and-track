package services

import "golang.org/x/sys/windows"

func defaultDownloadDir() (string, error) {
	// The export service creates the configured directory when needed.
	return windows.KnownFolderPath(windows.FOLDERID_Downloads, windows.KF_FLAG_DONT_VERIFY)
}
