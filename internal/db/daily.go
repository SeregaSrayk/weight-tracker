package db

import (
	"database/sql"
	"errors"
	"time"

	"weight-tracker/internal/models"
)

// StartOfDayUnix returns unix seconds for local noon of the day t falls in.
// Matches the frontend convention so calendar dates round-trip across timezones.
func StartOfDayUnix(t time.Time) int64 {
	d := time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, t.Location())
	return d.Unix()
}

// SnapToNoonLocal turns any unix timestamp into the local-noon timestamp for
// the same calendar day.
func SnapToNoonLocal(ts int64) int64 {
	t := time.Unix(ts, 0)
	noon := time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, time.Local)
	return noon.Unix()
}

func GetDailyLog(conn *sql.DB, date int64) (models.DailyLog, error) {
	dl := models.DailyLog{Date: date}
	err := conn.QueryRow(
		`SELECT calories, treadmill_seconds FROM daily_logs WHERE date = ?`, date,
	).Scan(&dl.Calories, &dl.TreadmillSeconds)
	if errors.Is(err, sql.ErrNoRows) {
		return dl, nil
	}
	return dl, err
}

func ListDailyLogs(conn *sql.DB, from, to int64) ([]models.DailyLog, error) {
	rows, err := conn.Query(
		`SELECT date, calories, treadmill_seconds FROM daily_logs
		 WHERE date >= ? AND date <= ? ORDER BY date ASC`,
		from, to,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.DailyLog{}
	for rows.Next() {
		var dl models.DailyLog
		if err := rows.Scan(&dl.Date, &dl.Calories, &dl.TreadmillSeconds); err != nil {
			return nil, err
		}
		out = append(out, dl)
	}
	return out, rows.Err()
}

func SetCalories(conn *sql.DB, date int64, calories int) error {
	if calories < 0 {
		calories = 0
	}
	_, err := conn.Exec(
		`INSERT INTO daily_logs(date, calories, treadmill_seconds, updated_at)
		 VALUES (?, ?, 0, unixepoch())
		 ON CONFLICT(date) DO UPDATE SET
		   calories = excluded.calories,
		   updated_at = unixepoch()`,
		date, calories,
	)
	return err
}

// recalcTreadmillTotal recomputes the daily treadmill_seconds total from
// finished sessions on the given date.
func recalcTreadmillTotal(tx *sql.Tx, date int64) error {
	var total int
	if err := tx.QueryRow(
		`SELECT COALESCE(SUM(seconds), 0) FROM treadmill_sessions
		 WHERE date = ? AND end_at IS NOT NULL`, date,
	).Scan(&total); err != nil {
		return err
	}
	_, err := tx.Exec(
		`INSERT INTO daily_logs(date, calories, treadmill_seconds, updated_at)
		 VALUES (?, 0, ?, unixepoch())
		 ON CONFLICT(date) DO UPDATE SET
		   treadmill_seconds = excluded.treadmill_seconds,
		   updated_at = unixepoch()`,
		date, total,
	)
	return err
}

func GetActiveTreadmill(conn *sql.DB) (models.TreadmillSession, bool, error) {
	var s models.TreadmillSession
	var endAt sql.NullInt64
	err := conn.QueryRow(
		`SELECT id, date, start_at, end_at, seconds, speed_kmh, distance_m FROM treadmill_sessions
		 WHERE end_at IS NULL ORDER BY start_at DESC LIMIT 1`,
	).Scan(&s.ID, &s.Date, &s.StartAt, &endAt, &s.Seconds, &s.SpeedKmh, &s.DistanceM)
	if errors.Is(err, sql.ErrNoRows) {
		return models.TreadmillSession{}, false, nil
	}
	if err != nil {
		return models.TreadmillSession{}, false, err
	}
	s.Active = true
	return s, true, nil
}

func StartTreadmill(conn *sql.DB, speedKmh float64) (models.TreadmillSession, error) {
	if existing, ok, err := GetActiveTreadmill(conn); err != nil {
		return models.TreadmillSession{}, err
	} else if ok {
		return existing, nil
	}
	if speedKmh < 0 {
		speedKmh = 0
	}
	now := time.Now()
	date := StartOfDayUnix(now)
	res, err := conn.Exec(
		`INSERT INTO treadmill_sessions(date, start_at, end_at, seconds, speed_kmh)
		 VALUES (?, ?, NULL, 0, ?)`,
		date, now.Unix(), speedKmh,
	)
	if err != nil {
		return models.TreadmillSession{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return models.TreadmillSession{}, err
	}
	return models.TreadmillSession{ID: id, Date: date, StartAt: now.Unix(), SpeedKmh: speedKmh, Active: true}, nil
}

func UpdateTreadmillSpeed(conn *sql.DB, id int64, speedKmh float64) error {
	if speedKmh < 0 {
		speedKmh = 0
	}
	_, err := conn.Exec(`UPDATE treadmill_sessions SET speed_kmh = ? WHERE id = ?`, speedKmh, id)
	return err
}

// UpdateTreadmillProgress is used by the BLE auto-recorder: it pushes the
// current speed and the running distance into an active session so the row
// reflects reality while the user is still on the belt. seconds isn't
// touched here — it's recomputed from start_at on Stop.
func UpdateTreadmillProgress(conn *sql.DB, id int64, speedKmh float64, distanceM int) error {
	if speedKmh < 0 {
		speedKmh = 0
	}
	if distanceM < 0 {
		distanceM = 0
	}
	_, err := conn.Exec(
		`UPDATE treadmill_sessions SET speed_kmh = ?, distance_m = ? WHERE id = ?`,
		speedKmh, distanceM, id,
	)
	return err
}

func StopTreadmill(conn *sql.DB) (models.TreadmillSession, error) {
	return StopTreadmillAt(conn, time.Now().Unix())
}

// StopTreadmillAt closes the active session using a supplied end_at
// timestamp instead of "now". Used by the BLE auto-recorder: when the
// silence watchdog notices the belt has stopped, the *real* end-of-session
// is the moment of the last non-zero data frame, not when the watchdog
// woke up (which is 30s later).
func StopTreadmillAt(conn *sql.DB, endAt int64) (models.TreadmillSession, error) {
	active, ok, err := GetActiveTreadmill(conn)
	if err != nil {
		return models.TreadmillSession{}, err
	}
	if !ok {
		return models.TreadmillSession{}, errors.New("нет активной сессии")
	}
	if endAt < active.StartAt {
		endAt = active.StartAt
	}
	seconds := endAt - active.StartAt
	if seconds < 0 {
		seconds = 0
	}
	tx, err := conn.Begin()
	if err != nil {
		return models.TreadmillSession{}, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(
		`UPDATE treadmill_sessions SET end_at = ?, seconds = ? WHERE id = ?`,
		endAt, seconds, active.ID,
	); err != nil {
		return models.TreadmillSession{}, err
	}
	if err := recalcTreadmillTotal(tx, active.Date); err != nil {
		return models.TreadmillSession{}, err
	}
	if err := tx.Commit(); err != nil {
		return models.TreadmillSession{}, err
	}
	return models.TreadmillSession{
		ID: active.ID, Date: active.Date, StartAt: active.StartAt,
		EndAt: endAt, Seconds: int(seconds), Active: false,
	}, nil
}

func ListTreadmillSessions(conn *sql.DB, date int64) ([]models.TreadmillSession, error) {
	rows, err := conn.Query(
		`SELECT id, date, start_at, end_at, seconds, speed_kmh, distance_m FROM treadmill_sessions
		 WHERE date = ? ORDER BY start_at ASC`, date,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.TreadmillSession{}
	for rows.Next() {
		var s models.TreadmillSession
		var endAt sql.NullInt64
		if err := rows.Scan(&s.ID, &s.Date, &s.StartAt, &endAt, &s.Seconds, &s.SpeedKmh, &s.DistanceM); err != nil {
			return nil, err
		}
		if endAt.Valid {
			s.EndAt = endAt.Int64
		} else {
			s.Active = true
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func ListTreadmillSessionsRange(conn *sql.DB, from, to int64) ([]models.TreadmillSession, error) {
	rows, err := conn.Query(
		`SELECT id, date, start_at, end_at, seconds, speed_kmh, distance_m FROM treadmill_sessions
		 WHERE date >= ? AND date <= ? AND end_at IS NOT NULL
		 ORDER BY date ASC, start_at ASC`, from, to,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.TreadmillSession{}
	for rows.Next() {
		var s models.TreadmillSession
		var endAt sql.NullInt64
		if err := rows.Scan(&s.ID, &s.Date, &s.StartAt, &endAt, &s.Seconds, &s.SpeedKmh, &s.DistanceM); err != nil {
			return nil, err
		}
		if endAt.Valid {
			s.EndAt = endAt.Int64
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func DeleteTreadmillSession(conn *sql.DB, id int64) error {
	var date int64
	if err := conn.QueryRow(`SELECT date FROM treadmill_sessions WHERE id = ?`, id).Scan(&date); err != nil {
		return err
	}
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM treadmill_sessions WHERE id = ?`, id); err != nil {
		return err
	}
	if err := recalcTreadmillTotal(tx, date); err != nil {
		return err
	}
	return tx.Commit()
}
