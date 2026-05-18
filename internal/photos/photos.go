package photos

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"weight-tracker/internal/paths"
)

var allowedExt = map[string]bool{
	".jpg":  true,
	".jpeg": true,
	".png":  true,
	".webp": true,
	".heic": true,
	".bmp":  true,
}

// Save copies srcPath into PhotosDir under a random 12-byte hex name and
// returns the basename (no directory).
func Save(srcPath string) (string, error) {
	ext := strings.ToLower(filepath.Ext(srcPath))
	if !allowedExt[ext] {
		return "", fmt.Errorf("unsupported photo type: %s", ext)
	}
	name, err := randomName()
	if err != nil {
		return "", err
	}
	rel := name + ext
	dir, err := paths.PhotosDir()
	if err != nil {
		return "", err
	}
	dst := filepath.Join(dir, rel)
	if err := copyFile(srcPath, dst); err != nil {
		return "", err
	}
	return rel, nil
}

// Delete removes a photo by its basename (refuses paths containing / \ or ..).
func Delete(rel string) error {
	if rel == "" {
		return nil
	}
	if strings.Contains(rel, "..") || strings.ContainsAny(rel, `/\`) {
		return fmt.Errorf("invalid photo path")
	}
	dir, err := paths.PhotosDir()
	if err != nil {
		return err
	}
	full := filepath.Join(dir, rel)
	if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Handler serves photos from /photos/<basename>. Path traversal is rejected.
func Handler(w http.ResponseWriter, r *http.Request) {
	const prefix = "/photos/"
	path := r.URL.Path
	if !strings.HasPrefix(path, prefix) {
		http.NotFound(w, r)
		return
	}
	rel := strings.TrimPrefix(path, prefix)
	if rel == "" || strings.Contains(rel, "..") || strings.ContainsAny(rel, `\/`) {
		http.NotFound(w, r)
		return
	}
	dir, err := paths.PhotosDir()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	full := filepath.Join(dir, rel)
	f, err := os.Open(full)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, full, stat.ModTime(), f)
}

func randomName() (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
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
