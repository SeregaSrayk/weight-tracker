package foldersync

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"weight-tracker/internal/db"
	"weight-tracker/internal/models"
)

// Folder-based sync. iOS Shortcut writes JSON files into <SyncFolder> (or
// <SyncFolder>/inbox/) and Google Drive / iCloud mirrors them to Windows. We
// poll the folder, parse, dedup by day, insert measurements, then move files
// to processed/ (or failed/ on error).
//
// Accepted JSON shapes:
//
//	{"weight": 75.3}                                    // ts = file mtime
//	{"weight": 75.3, "ts": 1715300000}                  // unix seconds
//	{"weight": 75.3, "date": "2026-05-10T08:30:00Z"}    // ISO 8601
//	{"weight": 75.3, "ts": 1715300000, "note": "утро"}  // optional note

type syncPayload struct {
	Weight float64 `json:"weight"`
	TS     int64   `json:"ts"`
	Date   string  `json:"date"`
	Note   string  `json:"note"`
}

type fileItem struct {
	name  string
	path  string
	mtime time.Time
}

// Scan processes new JSON drops in root and returns a summary of what changed.
func Scan(conn *sql.DB, root string) (models.FolderSyncResult, error) {
	res := models.FolderSyncResult{Files: []string{}}
	processedDir, failedDir, err := ensureSubdirs(root)
	if err != nil {
		res.Error = err.Error()
		return res, err
	}

	items := collectInputFiles(root)
	if inbox := filepath.Join(root, "inbox"); dirExists(inbox) {
		items = append(items, collectInputFiles(inbox)...)
	}
	// Process oldest first so the newest file wins on the same date (last write wins).
	sort.Slice(items, func(i, j int) bool { return items[i].mtime.Before(items[j].mtime) })

	existing, err := db.ListMeasurements(conn)
	if err != nil {
		res.Error = err.Error()
		return res, err
	}
	dayToID := map[int64]int64{}
	for _, m := range existing {
		dayToID[db.SnapToNoonLocal(m.Date)] = m.ID
	}

	for _, it := range items {
		action, err := processFile(conn, it.path, dayToID)
		if err != nil {
			res.Failed++
			res.Files = append(res.Files, it.name+" — ошибка: "+err.Error())
			moveTo(it.path, failedDir, it.name)
			writeErrLog(failedDir, it.name, err)
			continue
		}
		switch action {
		case "added":
			res.Added++
			res.Files = append(res.Files, it.name+" — добавлен")
		case "updated":
			res.Added++
			res.Files = append(res.Files, it.name+" — обновлён (тот же день)")
		default:
			res.Skipped++
			res.Files = append(res.Files, it.name+" — пропущен")
		}
		moveTo(it.path, processedDir, it.name)
	}
	res.LastScan = time.Now().Unix()
	return res, nil
}

func ensureSubdirs(root string) (processed, failed string, err error) {
	if root == "" {
		return "", "", errors.New("папка для синка не указана")
	}
	processed = filepath.Join(root, "processed")
	failed = filepath.Join(root, "failed")
	for _, d := range []string{processed, failed} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return "", "", fmt.Errorf("создать %s: %w", d, err)
		}
	}
	return
}

func collectInputFiles(dir string) []fileItem {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := []fileItem{}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		lowName := strings.ToLower(name)
		if !strings.HasSuffix(lowName, ".json") && !strings.HasSuffix(lowName, ".txt") {
			continue
		}
		full := filepath.Join(dir, name)
		fi, err := os.Stat(full)
		if err != nil {
			continue
		}
		out = append(out, fileItem{name: name, path: full, mtime: fi.ModTime()})
	}
	return out
}

var (
	weightFieldRe = regexp.MustCompile(`(?i)"?weight"?\s*[:=]\s*(-?\d+(?:[.,]\d+)?)`)
	tsFieldRe     = regexp.MustCompile(`(?i)"?ts"?\s*[:=]\s*(\d{9,11})`)
	dateFieldRe   = regexp.MustCompile(`(?i)"?date"?\s*[:=]\s*"?([\d\-T:Z+\. ]{10,})"?`)
	firstNumberRe = regexp.MustCompile(`-?\d+(?:[.,]\d+)?`)
)

// processFile returns "added" / "updated" / "" depending on what was done.
func processFile(conn *sql.DB, path string, dayToID map[int64]int64) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(string(data))
	if text == "" {
		return "", errors.New("пустой файл")
	}

	var p syncPayload
	if jsonErr := json.Unmarshal([]byte(text), &p); jsonErr != nil {
		// Lenient fallback for broken JSON like {"weight": 75.3 \n 75.3 \n 74.8}
		// or plain "75.3 кг" / "weight=75.3" / "75.3".
		if m := weightFieldRe.FindStringSubmatch(text); len(m) >= 2 {
			if v, err := strconv.ParseFloat(strings.Replace(m[1], ",", ".", 1), 64); err == nil {
				p.Weight = v
			}
		}
		if p.Weight == 0 {
			for _, m := range firstNumberRe.FindAllString(text, -1) {
				if v, err := strconv.ParseFloat(strings.Replace(m, ",", ".", 1), 64); err == nil {
					if v >= 20 && v <= 500 {
						p.Weight = v
						break
					}
				}
			}
		}
		if p.Weight == 0 {
			return "", fmt.Errorf("парсинг: %w", jsonErr)
		}
		if m := tsFieldRe.FindStringSubmatch(text); len(m) >= 2 {
			if v, err := strconv.ParseInt(m[1], 10, 64); err == nil {
				p.TS = v
			}
		}
		if p.Date == "" {
			if m := dateFieldRe.FindStringSubmatch(text); len(m) >= 2 {
				p.Date = strings.TrimSpace(m[1])
			}
		}
	}
	if p.Weight <= 0 || p.Weight > 500 {
		return "", fmt.Errorf("некорректный weight: %v", p.Weight)
	}

	var ts int64
	switch {
	case p.TS > 0:
		ts = p.TS
	case p.Date != "":
		t, err := parseFlexibleTime(p.Date)
		if err != nil {
			return "", fmt.Errorf("парсинг date: %w", err)
		}
		ts = t.Unix()
	default:
		fi, err := os.Stat(path)
		if err != nil {
			return "", err
		}
		ts = fi.ModTime().Unix()
	}

	day := db.SnapToNoonLocal(ts)
	note := p.Note
	if note == "" {
		note = "Авто-синк"
	}
	if existingID, ok := dayToID[day]; ok {
		if err := db.UpdateMeasurementWeightNote(conn, existingID, p.Weight, note); err != nil {
			return "", err
		}
		return "updated", nil
	}
	m, err := db.InsertMeasurement(conn, models.MeasurementInput{
		Date:   day,
		Weight: p.Weight,
		Note:   note,
	})
	if err != nil {
		return "", err
	}
	dayToID[day] = m.ID
	return "added", nil
}

func parseFlexibleTime(s string) (time.Time, error) {
	layouts := []string{
		time.RFC3339,
		time.RFC3339Nano,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			return t, nil
		}
		if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("неизвестный формат даты: %s", s)
}

func moveTo(srcPath, destDir, name string) {
	dest := filepath.Join(destDir, name)
	// If dest exists, append a nanosecond stamp to avoid clobbering.
	if _, err := os.Stat(dest); err == nil {
		ext := filepath.Ext(name)
		base := strings.TrimSuffix(name, ext)
		dest = filepath.Join(destDir, fmt.Sprintf("%s-%d%s", base, time.Now().UnixNano(), ext))
	}
	_ = os.Rename(srcPath, dest)
}

func writeErrLog(dir, name string, e error) {
	logPath := filepath.Join(dir, name+".err")
	_ = os.WriteFile(logPath, []byte(e.Error()), 0o644)
}

func dirExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}
