package backup

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"weight-tracker/internal/paths"
)

// Run copies the live DB and the photos directory into a timestamped folder
// inside destDir and returns the created folder path.
func Run(destDir string) (string, error) {
	if destDir == "" {
		return "", fmt.Errorf("backup directory is not configured")
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}

	stamp := time.Now().Format("20060102-150405")
	target := filepath.Join(destDir, "weight-tracker-backup-"+stamp)
	if err := os.MkdirAll(target, 0o755); err != nil {
		return "", err
	}

	dbSrc, err := paths.DBPath()
	if err != nil {
		return "", err
	}
	if err := copyFile(dbSrc, filepath.Join(target, filepath.Base(dbSrc))); err != nil {
		return "", err
	}

	photosSrc, err := paths.PhotosDir()
	if err != nil {
		return "", err
	}
	photosDst := filepath.Join(target, "photos")
	if err := copyDir(photosSrc, photosDst); err != nil {
		return "", err
	}
	return target, nil
}

func copyDir(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := copyDir(s, d); err != nil {
				return err
			}
			continue
		}
		if err := copyFile(s, d); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return nil
}
