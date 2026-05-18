package models

type Measurement struct {
	ID         int64    `json:"id"`
	Date       int64    `json:"date"`
	Weight     float64  `json:"weight"`
	Note       string   `json:"note"`
	PhotoPaths []string `json:"photoPaths"`
	CreatedAt  int64    `json:"createdAt"`
}

type MeasurementInput struct {
	Date       int64    `json:"date"`
	Weight     float64  `json:"weight"`
	Note       string   `json:"note"`
	PhotoPaths []string `json:"photoPaths"`
}

type Goal struct {
	StartWeight  float64 `json:"startWeight"`
	TargetWeight float64 `json:"targetWeight"`
	StartDate    int64   `json:"startDate"`
	TargetDate   int64   `json:"targetDate"`
	HasGoal      bool    `json:"hasGoal"`
}

type GoalInput struct {
	StartWeight  float64 `json:"startWeight"`
	TargetWeight float64 `json:"targetWeight"`
	StartDate    int64   `json:"startDate"`
	TargetDate   int64   `json:"targetDate"`
}

type Settings struct {
	Theme          string `json:"theme"`
	ReminderDays   int    `json:"reminderDays"`
	LastReminderAt int64  `json:"lastReminderAt"`
	BackupDir      string `json:"backupDir"`
	AutoBackupDays int    `json:"autoBackupDays"`
	LastBackupAt   int64  `json:"lastBackupAt"`
	Autostart      bool   `json:"autostart"`
	CloseToTray    bool   `json:"closeToTray"`
	Sex            string `json:"sex"`
	HeightCm       int    `json:"heightCm"`
	BirthYear      int    `json:"birthYear"`

	SyncFolder          string `json:"syncFolder"`
	SyncEnabled         bool   `json:"syncEnabled"`
	SyncIntervalSeconds int    `json:"syncIntervalSeconds"`
	LastFolderSyncAt    int64  `json:"lastFolderSyncAt"`

	// TreadmillTrackingMode: "auto" (default) or "manual". In auto mode the
	// app records sessions from the BLE data stream; in manual mode the
	// DailyPanel's Start/Stop UI is shown and the BLE auto-recorder is a
	// no-op.
	TreadmillTrackingMode string `json:"treadmillTrackingMode"`
}

type FolderSyncResult struct {
	Added    int      `json:"added"`
	Skipped  int      `json:"skipped"`
	Failed   int      `json:"failed"`
	Files    []string `json:"files"`
	LastScan int64    `json:"lastScan"`
	Error    string   `json:"error"`
}

type AppPaths struct {
	AppDataDir string `json:"appDataDir"`
	PhotosDir  string `json:"photosDir"`
	DBPath     string `json:"dbPath"`
}

type DailyLog struct {
	Date             int64 `json:"date"`
	Calories         int   `json:"calories"`
	TreadmillSeconds int   `json:"treadmillSeconds"`
}

type TreadmillSession struct {
	ID        int64   `json:"id"`
	Date      int64   `json:"date"`
	StartAt   int64   `json:"startAt"`
	EndAt     int64   `json:"endAt"`
	Seconds   int     `json:"seconds"`
	SpeedKmh  float64 `json:"speedKmh"`
	DistanceM int     `json:"distanceM"`
	Active    bool    `json:"active"`
}
