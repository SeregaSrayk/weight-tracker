package paths

import (
	"os"
	"path/filepath"
)

const appDirName = "WeightTracker"

// AppDataDir returns %APPDATA%/WeightTracker (Windows) — created if missing.
func AppDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, appDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// PhotosDir returns the photos subdirectory inside AppDataDir.
func PhotosDir() (string, error) {
	base, err := AppDataDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "photos")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// DBPath returns the SQLite database file path inside AppDataDir.
func DBPath() (string, error) {
	base, err := AppDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "weight-tracker.db"), nil
}
