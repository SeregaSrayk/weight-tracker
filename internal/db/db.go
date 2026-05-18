package db

import (
	"database/sql"
	"errors"
	"strconv"

	_ "modernc.org/sqlite"

	"weight-tracker/internal/models"
)

const schema = `
CREATE TABLE IF NOT EXISTS measurements (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    date INTEGER NOT NULL,
    weight REAL NOT NULL,
    note TEXT NOT NULL DEFAULT '',
    photo_path TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX IF NOT EXISTS idx_measurements_date ON measurements(date);

CREATE TABLE IF NOT EXISTS measurement_photos (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    measurement_id INTEGER NOT NULL REFERENCES measurements(id) ON DELETE CASCADE,
    photo_path TEXT NOT NULL,
    sort_order INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_measurement_photos_mid ON measurement_photos(measurement_id);

CREATE TABLE IF NOT EXISTS goal (
    id INTEGER PRIMARY KEY CHECK(id = 1),
    start_weight REAL NOT NULL,
    target_weight REAL NOT NULL,
    start_date INTEGER NOT NULL,
    target_date INTEGER NOT NULL,
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS daily_logs (
    date INTEGER PRIMARY KEY,
    calories INTEGER NOT NULL DEFAULT 0,
    treadmill_seconds INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS treadmill_sessions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    date INTEGER NOT NULL,
    start_at INTEGER NOT NULL,
    end_at INTEGER,
    seconds INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_treadmill_sessions_date ON treadmill_sessions(date);
CREATE INDEX IF NOT EXISTS idx_treadmill_sessions_active ON treadmill_sessions(end_at) WHERE end_at IS NULL;
`

// Open returns a *sql.DB with schema applied and idempotent migrations run.
func Open(path string) (*sql.DB, error) {
	dsn := path + "?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if err := conn.Ping(); err != nil {
		return nil, err
	}
	if _, err := conn.Exec(schema); err != nil {
		return nil, err
	}
	if _, err := conn.Exec(`
		INSERT INTO measurement_photos (measurement_id, photo_path, sort_order)
		SELECT id, photo_path, 0 FROM measurements
		WHERE photo_path != ''
		  AND NOT EXISTS (SELECT 1 FROM measurement_photos mp WHERE mp.measurement_id = measurements.id)
	`); err != nil {
		return nil, err
	}
	if err := addColumnIfMissing(conn, "treadmill_sessions", "speed_kmh", "REAL NOT NULL DEFAULT 0"); err != nil {
		return nil, err
	}
	if err := addColumnIfMissing(conn, "treadmill_sessions", "distance_m", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return nil, err
	}
	return conn, nil
}

func addColumnIfMissing(conn *sql.DB, table, column, decl string) error {
	rows, err := conn.Query(`SELECT name FROM pragma_table_info(?)`, table)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	_, err = conn.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + column + ` ` + decl)
	return err
}

func ListMeasurements(conn *sql.DB) ([]models.Measurement, error) {
	rows, err := conn.Query(`SELECT id, date, weight, note, created_at FROM measurements ORDER BY date ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Measurement{}
	idx := map[int64]int{}
	for rows.Next() {
		var m models.Measurement
		if err := rows.Scan(&m.ID, &m.Date, &m.Weight, &m.Note, &m.CreatedAt); err != nil {
			return nil, err
		}
		m.PhotoPaths = []string{}
		idx[m.ID] = len(out)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	prows, err := conn.Query(`SELECT measurement_id, photo_path FROM measurement_photos ORDER BY measurement_id, sort_order, id`)
	if err != nil {
		return nil, err
	}
	defer prows.Close()
	for prows.Next() {
		var mid int64
		var p string
		if err := prows.Scan(&mid, &p); err != nil {
			return nil, err
		}
		if i, ok := idx[mid]; ok {
			out[i].PhotoPaths = append(out[i].PhotoPaths, p)
		}
	}
	return out, prows.Err()
}

func UpdateMeasurementWeightNote(conn *sql.DB, id int64, weight float64, note string) error {
	_, err := conn.Exec(`UPDATE measurements SET weight = ?, note = ? WHERE id = ?`, weight, note, id)
	return err
}

func InsertMeasurement(conn *sql.DB, in models.MeasurementInput) (models.Measurement, error) {
	tx, err := conn.Begin()
	if err != nil {
		return models.Measurement{}, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(
		`INSERT INTO measurements(date, weight, note, photo_path) VALUES (?, ?, ?, '')`,
		in.Date, in.Weight, in.Note,
	)
	if err != nil {
		return models.Measurement{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return models.Measurement{}, err
	}
	if err := insertPhotos(tx, id, in.PhotoPaths); err != nil {
		return models.Measurement{}, err
	}
	if err := tx.Commit(); err != nil {
		return models.Measurement{}, err
	}
	return GetMeasurement(conn, id)
}

func UpdateMeasurement(conn *sql.DB, id int64, in models.MeasurementInput) (models.Measurement, error) {
	tx, err := conn.Begin()
	if err != nil {
		return models.Measurement{}, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(
		`UPDATE measurements SET date = ?, weight = ?, note = ? WHERE id = ?`,
		in.Date, in.Weight, in.Note, id,
	); err != nil {
		return models.Measurement{}, err
	}
	if _, err := tx.Exec(`DELETE FROM measurement_photos WHERE measurement_id = ?`, id); err != nil {
		return models.Measurement{}, err
	}
	if err := insertPhotos(tx, id, in.PhotoPaths); err != nil {
		return models.Measurement{}, err
	}
	if err := tx.Commit(); err != nil {
		return models.Measurement{}, err
	}
	return GetMeasurement(conn, id)
}

func insertPhotos(tx *sql.Tx, measurementID int64, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	stmt, err := tx.Prepare(`INSERT INTO measurement_photos(measurement_id, photo_path, sort_order) VALUES (?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for i, p := range paths {
		if p == "" {
			continue
		}
		if _, err := stmt.Exec(measurementID, p, i); err != nil {
			return err
		}
	}
	return nil
}

func GetMeasurement(conn *sql.DB, id int64) (models.Measurement, error) {
	var m models.Measurement
	if err := conn.QueryRow(
		`SELECT id, date, weight, note, created_at FROM measurements WHERE id = ?`,
		id,
	).Scan(&m.ID, &m.Date, &m.Weight, &m.Note, &m.CreatedAt); err != nil {
		return models.Measurement{}, err
	}
	rows, err := conn.Query(
		`SELECT photo_path FROM measurement_photos WHERE measurement_id = ? ORDER BY sort_order, id`,
		id,
	)
	if err != nil {
		return models.Measurement{}, err
	}
	defer rows.Close()
	m.PhotoPaths = []string{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return models.Measurement{}, err
		}
		m.PhotoPaths = append(m.PhotoPaths, p)
	}
	return m, rows.Err()
}

// DeleteMeasurement removes a measurement and returns photo paths that
// should also be deleted from disk by the caller.
func DeleteMeasurement(conn *sql.DB, id int64) ([]string, error) {
	rows, err := conn.Query(`SELECT photo_path FROM measurement_photos WHERE measurement_id = ?`, id)
	if err != nil {
		return nil, err
	}
	var photos []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			rows.Close()
			return nil, err
		}
		photos = append(photos, p)
	}
	rows.Close()

	var legacy string
	if err := conn.QueryRow(`SELECT photo_path FROM measurements WHERE id = ?`, id).Scan(&legacy); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if legacy != "" {
		photos = append(photos, legacy)
	}
	if _, err := conn.Exec(`DELETE FROM measurements WHERE id = ?`, id); err != nil {
		return nil, err
	}
	return photos, nil
}

func GetGoal(conn *sql.DB) (models.Goal, error) {
	var g models.Goal
	err := conn.QueryRow(
		`SELECT start_weight, target_weight, start_date, target_date FROM goal WHERE id = 1`,
	).Scan(&g.StartWeight, &g.TargetWeight, &g.StartDate, &g.TargetDate)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Goal{HasGoal: false}, nil
	}
	if err != nil {
		return models.Goal{}, err
	}
	g.HasGoal = true
	return g, nil
}

func SetGoal(conn *sql.DB, in models.GoalInput) error {
	_, err := conn.Exec(
		`INSERT INTO goal(id, start_weight, target_weight, start_date, target_date)
		 VALUES (1, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   start_weight = excluded.start_weight,
		   target_weight = excluded.target_weight,
		   start_date = excluded.start_date,
		   target_date = excluded.target_date,
		   updated_at = unixepoch()`,
		in.StartWeight, in.TargetWeight, in.StartDate, in.TargetDate,
	)
	return err
}

func ClearGoal(conn *sql.DB) error {
	_, err := conn.Exec(`DELETE FROM goal WHERE id = 1`)
	return err
}

func getSetting(conn *sql.DB, key, def string) string {
	var v string
	err := conn.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if err != nil {
		return def
	}
	return v
}

// GetSetting is the exported counterpart of getSetting — single-key read
// from the settings table, returning def if the row is missing or unreadable.
func GetSetting(conn *sql.DB, key, def string) string {
	return getSetting(conn, key, def)
}

// SetSetting upserts a single string key into the settings table.
func SetSetting(conn *sql.DB, key, value string) error {
	_, err := conn.Exec(
		`INSERT INTO settings(key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value,
	)
	return err
}

func GetSettings(conn *sql.DB) models.Settings {
	s := models.Settings{
		Theme:     getSetting(conn, "theme", "system"),
		BackupDir: getSetting(conn, "backupDir", ""),
	}
	s.ReminderDays = atoiOr(getSetting(conn, "reminderDays", "14"), 14)
	s.LastReminderAt = atoi64Or(getSetting(conn, "lastReminderAt", "0"), 0)
	s.AutoBackupDays = atoiOr(getSetting(conn, "autoBackupDays", "7"), 7)
	s.LastBackupAt = atoi64Or(getSetting(conn, "lastBackupAt", "0"), 0)
	s.CloseToTray = getSetting(conn, "closeToTray", "1") != "0"
	s.Sex = getSetting(conn, "sex", "")
	s.HeightCm = atoiOr(getSetting(conn, "heightCm", "0"), 0)
	s.BirthYear = atoiOr(getSetting(conn, "birthYear", "0"), 0)
	s.SyncFolder = getSetting(conn, "syncFolder", "")
	s.SyncEnabled = getSetting(conn, "syncEnabled", "0") == "1"
	s.SyncIntervalSeconds = atoiOr(getSetting(conn, "syncIntervalSeconds", "30"), 30)
	s.LastFolderSyncAt = atoi64Or(getSetting(conn, "lastFolderSyncAt", "0"), 0)
	s.TreadmillTrackingMode = getSetting(conn, "treadmillTrackingMode", "auto")
	return s
}

func SaveSettings(conn *sql.DB, s models.Settings) error {
	closeToTray := "0"
	if s.CloseToTray {
		closeToTray = "1"
	}
	pairs := []struct{ k, v string }{
		{"theme", s.Theme},
		{"reminderDays", strconv.Itoa(s.ReminderDays)},
		{"lastReminderAt", strconv.FormatInt(s.LastReminderAt, 10)},
		{"backupDir", s.BackupDir},
		{"autoBackupDays", strconv.Itoa(s.AutoBackupDays)},
		{"lastBackupAt", strconv.FormatInt(s.LastBackupAt, 10)},
		{"closeToTray", closeToTray},
		{"sex", s.Sex},
		{"heightCm", strconv.Itoa(s.HeightCm)},
		{"birthYear", strconv.Itoa(s.BirthYear)},
		{"syncFolder", s.SyncFolder},
		{"syncEnabled", boolToStr(s.SyncEnabled)},
		{"syncIntervalSeconds", strconv.Itoa(s.SyncIntervalSeconds)},
		{"lastFolderSyncAt", strconv.FormatInt(s.LastFolderSyncAt, 10)},
		{"treadmillTrackingMode", normalizeTrackingMode(s.TreadmillTrackingMode)},
	}
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(
		`INSERT INTO settings(key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
	)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, p := range pairs {
		if _, err := stmt.Exec(p.k, p.v); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func boolToStr(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func normalizeTrackingMode(s string) string {
	if s == "manual" {
		return "manual"
	}
	return "auto"
}

func atoiOr(s string, def int) int {
	v, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return v
}

func atoi64Or(s string, def int64) int64 {
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return def
	}
	return v
}
