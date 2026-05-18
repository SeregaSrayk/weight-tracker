package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"weight-tracker/internal/autostart"
	"weight-tracker/internal/backup"
	"weight-tracker/internal/csvexport"
	"weight-tracker/internal/db"
	"weight-tracker/internal/foldersync"
	"weight-tracker/internal/models"
	"weight-tracker/internal/notify"
	"weight-tracker/internal/paths"
	"weight-tracker/internal/photos"
)

// App is the type bound to Wails. Every exported method is callable from JS.
type App struct {
	ctx              context.Context
	conn             *sql.DB
	startMinimized   bool
	actuallyQuitting atomic.Bool
}

// New constructs a fresh App. startMinimized hides the window on first paint.
func New(startMinimized bool) *App {
	return &App{startMinimized: startMinimized}
}

// Context returns the Wails runtime context (nil before Startup).
func (a *App) Context() context.Context { return a.ctx }

// Startup is wired to options.App.OnStartup.
func (a *App) Startup(ctx context.Context) {
	a.ctx = ctx

	dbp, err := paths.DBPath()
	if err != nil {
		runtime.LogErrorf(ctx, "paths.DBPath: %v", err)
		return
	}
	conn, err := db.Open(dbp)
	if err != nil {
		runtime.LogErrorf(ctx, "db.Open: %v", err)
		return
	}
	a.conn = conn

	go a.backgroundChecks()
	go a.folderSyncLoop()
	go a.initTreadmillBLE()
}

// OnDomReady is wired to options.App.OnDomReady.
func (a *App) OnDomReady(_ context.Context) {
	if a.startMinimized && a.ctx != nil {
		runtime.WindowHide(a.ctx)
	}
}

// OnBeforeClose is wired to options.App.OnBeforeClose; returning true
// cancels the close (so we can hide-to-tray instead).
func (a *App) OnBeforeClose(ctx context.Context) bool {
	if a.actuallyQuitting.Load() {
		return false
	}
	if a.conn == nil {
		return false
	}
	s := db.GetSettings(a.conn)
	if !s.CloseToTray {
		return false
	}
	runtime.WindowHide(ctx)
	return true
}

// RequestQuit is called from the tray "Exit" item; it bypasses the
// hide-to-tray short-circuit in OnBeforeClose.
func (a *App) RequestQuit() {
	a.actuallyQuitting.Store(true)
	if a.ctx != nil {
		runtime.Quit(a.ctx)
	}
}

// OnSecondInstance brings the existing window to the front when the user
// launches the exe a second time. Forces focus via brief AlwaysOnTop toggle —
// Windows blocks plain Show from a non-foreground process.
func (a *App) OnSecondInstance(_ options.SecondInstanceData) {
	if a.ctx == nil {
		return
	}
	runtime.WindowShow(a.ctx)
	runtime.WindowUnminimise(a.ctx)
	runtime.WindowSetAlwaysOnTop(a.ctx, true)
	runtime.WindowSetAlwaysOnTop(a.ctx, false)
}

// Shutdown is wired to options.App.OnShutdown.
func (a *App) Shutdown(_ context.Context) {
	if a.conn != nil {
		_ = a.conn.Close()
	}
}

func (a *App) backgroundChecks() {
	time.Sleep(2 * time.Second)
	if a.conn == nil {
		return
	}
	a.maybeRemind()
	a.maybeAutoBackup()
}

func (a *App) maybeRemind() {
	s := db.GetSettings(a.conn)
	if s.ReminderDays <= 0 {
		return
	}
	items, err := db.ListMeasurements(a.conn)
	if err != nil || len(items) == 0 {
		return
	}
	last := items[len(items)-1]
	if time.Since(time.Unix(last.Date, 0)) < time.Duration(s.ReminderDays)*24*time.Hour {
		return
	}
	if s.LastReminderAt > 0 && time.Since(time.Unix(s.LastReminderAt, 0)) < 24*time.Hour {
		return
	}
	_ = notify.Send("Время взвеситься", fmt.Sprintf("Прошло больше %d дней с последнего замера", s.ReminderDays))
	_ = db.SetSetting(a.conn, "lastReminderAt", strconv.FormatInt(time.Now().Unix(), 10))
}

func (a *App) maybeAutoBackup() {
	s := db.GetSettings(a.conn)
	if s.AutoBackupDays <= 0 || s.BackupDir == "" {
		return
	}
	if s.LastBackupAt > 0 && time.Since(time.Unix(s.LastBackupAt, 0)) < time.Duration(s.AutoBackupDays)*24*time.Hour {
		return
	}
	if _, err := backup.Run(s.BackupDir); err != nil {
		runtime.LogErrorf(a.ctx, "auto-backup: %v", err)
		return
	}
	_ = db.SetSetting(a.conn, "lastBackupAt", strconv.FormatInt(time.Now().Unix(), 10))
}

func (a *App) ListMeasurements() ([]models.Measurement, error) {
	if a.conn == nil {
		return nil, errors.New("database not initialized")
	}
	return db.ListMeasurements(a.conn)
}

func (a *App) AddMeasurement(in models.MeasurementInput) (models.Measurement, error) {
	if a.conn == nil {
		return models.Measurement{}, errors.New("database not initialized")
	}
	return db.InsertMeasurement(a.conn, in)
}

func (a *App) UpdateMeasurement(id int64, in models.MeasurementInput) (models.Measurement, error) {
	if a.conn == nil {
		return models.Measurement{}, errors.New("database not initialized")
	}
	return db.UpdateMeasurement(a.conn, id, in)
}

func (a *App) DeleteMeasurement(id int64) error {
	if a.conn == nil {
		return errors.New("database not initialized")
	}
	photoPaths, err := db.DeleteMeasurement(a.conn, id)
	if err != nil {
		return err
	}
	for _, p := range photoPaths {
		_ = photos.Delete(p)
	}
	return nil
}

func (a *App) PickPhoto() (string, error) {
	src, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Выберите фото",
		Filters: []runtime.FileFilter{
			{DisplayName: "Изображения", Pattern: "*.jpg;*.jpeg;*.png;*.webp;*.heic;*.bmp"},
		},
	})
	if err != nil {
		return "", err
	}
	if src == "" {
		return "", nil
	}
	return photos.Save(src)
}

func (a *App) RemovePhoto(rel string) error {
	return photos.Delete(rel)
}

func (a *App) GetGoal() (models.Goal, error) {
	if a.conn == nil {
		return models.Goal{}, errors.New("database not initialized")
	}
	return db.GetGoal(a.conn)
}

func (a *App) SetGoal(in models.GoalInput) error {
	if a.conn == nil {
		return errors.New("database not initialized")
	}
	return db.SetGoal(a.conn, in)
}

func (a *App) ClearGoal() error {
	if a.conn == nil {
		return errors.New("database not initialized")
	}
	return db.ClearGoal(a.conn)
}

func (a *App) GetSettings() (models.Settings, error) {
	if a.conn == nil {
		return models.Settings{}, errors.New("database not initialized")
	}
	s := db.GetSettings(a.conn)
	s.Autostart = autostart.Enabled()
	return s, nil
}

func (a *App) UpdateSettings(s models.Settings) error {
	if a.conn == nil {
		return errors.New("database not initialized")
	}
	if err := db.SaveSettings(a.conn, s); err != nil {
		return err
	}
	if err := autostart.Set(s.Autostart); err != nil {
		return fmt.Errorf("autostart: %w", err)
	}
	return nil
}

func (a *App) ExportCSV() (string, error) {
	if a.conn == nil {
		return "", errors.New("database not initialized")
	}
	items, err := db.ListMeasurements(a.conn)
	if err != nil {
		return "", err
	}
	defaultName := "weight-tracker-" + time.Now().Format("2006-01-02") + ".csv"
	target, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Сохранить CSV",
		DefaultFilename: defaultName,
		Filters: []runtime.FileFilter{
			{DisplayName: "CSV", Pattern: "*.csv"},
		},
	})
	if err != nil || target == "" {
		return "", err
	}
	if filepath.Ext(target) == "" {
		target += ".csv"
	}
	if err := csvexport.Export(target, items); err != nil {
		return "", err
	}
	return target, nil
}

func (a *App) PickBackupDir() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Выберите папку для бэкапов",
	})
}

func (a *App) BackupNow() (string, error) {
	if a.conn == nil {
		return "", errors.New("database not initialized")
	}
	s := db.GetSettings(a.conn)
	dir := s.BackupDir
	if dir == "" {
		picked, err := a.PickBackupDir()
		if err != nil || picked == "" {
			return "", err
		}
		dir = picked
		s.BackupDir = picked
		_ = db.SaveSettings(a.conn, s)
	}
	target, err := backup.Run(dir)
	if err != nil {
		return "", err
	}
	_ = db.SetSetting(a.conn, "lastBackupAt", strconv.FormatInt(time.Now().Unix(), 10))
	return target, nil
}

func (a *App) TestNotification() error {
	return notify.Send("Weight Tracker", "Тестовое уведомление работает")
}

func (a *App) GetAppPaths() (models.AppPaths, error) {
	ad, err := paths.AppDataDir()
	if err != nil {
		return models.AppPaths{}, err
	}
	pd, err := paths.PhotosDir()
	if err != nil {
		return models.AppPaths{}, err
	}
	dp, err := paths.DBPath()
	if err != nil {
		return models.AppPaths{}, err
	}
	return models.AppPaths{AppDataDir: ad, PhotosDir: pd, DBPath: dp}, nil
}

func (a *App) OpenAppDataFolder() error {
	ad, err := paths.AppDataDir()
	if err != nil {
		return err
	}
	return exec.Command("explorer", ad).Start()
}

func (a *App) GetDailyLog(date int64) (models.DailyLog, error) {
	if a.conn == nil {
		return models.DailyLog{}, errors.New("database not initialized")
	}
	return db.GetDailyLog(a.conn, date)
}

func (a *App) ListDailyLogs(from, to int64) ([]models.DailyLog, error) {
	if a.conn == nil {
		return nil, errors.New("database not initialized")
	}
	return db.ListDailyLogs(a.conn, from, to)
}

func (a *App) SetCalories(date int64, calories int) error {
	if a.conn == nil {
		return errors.New("database not initialized")
	}
	return db.SetCalories(a.conn, date, calories)
}

func (a *App) StartTreadmill(speedKmh float64) (models.TreadmillSession, error) {
	if a.conn == nil {
		return models.TreadmillSession{}, errors.New("database not initialized")
	}
	return db.StartTreadmill(a.conn, speedKmh)
}

func (a *App) UpdateTreadmillSpeed(id int64, speedKmh float64) error {
	if a.conn == nil {
		return errors.New("database not initialized")
	}
	return db.UpdateTreadmillSpeed(a.conn, id, speedKmh)
}

func (a *App) StopTreadmill() (models.TreadmillSession, error) {
	if a.conn == nil {
		return models.TreadmillSession{}, errors.New("database not initialized")
	}
	return db.StopTreadmill(a.conn)
}

func (a *App) GetActiveTreadmillSession() (models.TreadmillSession, error) {
	if a.conn == nil {
		return models.TreadmillSession{}, errors.New("database not initialized")
	}
	s, ok, err := db.GetActiveTreadmill(a.conn)
	if err != nil {
		return models.TreadmillSession{}, err
	}
	if !ok {
		return models.TreadmillSession{}, nil
	}
	return s, nil
}

func (a *App) ListTreadmillSessions(date int64) ([]models.TreadmillSession, error) {
	if a.conn == nil {
		return nil, errors.New("database not initialized")
	}
	return db.ListTreadmillSessions(a.conn, date)
}

func (a *App) ListTreadmillSessionsRange(from, to int64) ([]models.TreadmillSession, error) {
	if a.conn == nil {
		return nil, errors.New("database not initialized")
	}
	return db.ListTreadmillSessionsRange(a.conn, from, to)
}

func (a *App) DeleteTreadmillSession(id int64) error {
	if a.conn == nil {
		return errors.New("database not initialized")
	}
	return db.DeleteTreadmillSession(a.conn, id)
}

func (a *App) PickSyncFolder() (string, error) {
	defDir := ""
	if home, err := os.UserHomeDir(); err == nil {
		// Prefer iCloud Drive if user has it installed.
		candidates := []string{
			filepath.Join(home, "iCloudDrive"),
			filepath.Join(home, "Google Drive"),
		}
		for _, c := range candidates {
			if fi, err := os.Stat(c); err == nil && fi.IsDir() {
				defDir = c
				break
			}
		}
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Выберите папку для авто-синка (iCloud Drive / Google Drive)",
		DefaultDirectory: defDir,
	})
}

func (a *App) OpenSyncSubfolder(sub string) error {
	if a.conn == nil {
		return errors.New("database not initialized")
	}
	s := db.GetSettings(a.conn)
	if s.SyncFolder == "" {
		return errors.New("папка для синка не указана")
	}
	target := s.SyncFolder
	switch sub {
	case "":
		// open root
	case "processed", "failed", "inbox":
		target = filepath.Join(s.SyncFolder, sub)
	default:
		return fmt.Errorf("неизвестная подпапка: %s", sub)
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return err
	}
	return exec.Command("explorer", target).Start()
}

func (a *App) ScanSyncFolderNow() (models.FolderSyncResult, error) {
	if a.conn == nil {
		return models.FolderSyncResult{}, errors.New("database not initialized")
	}
	s := db.GetSettings(a.conn)
	if s.SyncFolder == "" {
		return models.FolderSyncResult{}, errors.New("папка для синка не указана")
	}
	res, err := foldersync.Scan(a.conn, s.SyncFolder)
	if err == nil && res.LastScan > 0 {
		_ = db.SetSetting(a.conn, "lastFolderSyncAt", strconv.FormatInt(res.LastScan, 10))
	}
	return res, err
}

func (a *App) folderSyncLoop() {
	for {
		select {
		case <-a.ctx.Done():
			return
		default:
		}
		s := db.GetSettings(a.conn)
		interval := s.SyncIntervalSeconds
		if interval < 5 {
			interval = 30
		}
		if !s.SyncEnabled || s.SyncFolder == "" {
			select {
			case <-a.ctx.Done():
				return
			case <-time.After(15 * time.Second):
			}
			continue
		}
		res, err := foldersync.Scan(a.conn, s.SyncFolder)
		if err != nil {
			runtime.LogErrorf(a.ctx, "folder sync: %v", err)
		} else if res.Added > 0 || res.Failed > 0 {
			runtime.LogInfof(a.ctx, "folder sync: +%d добавлено, %d пропущено, %d ошибок", res.Added, res.Skipped, res.Failed)
			runtime.EventsEmit(a.ctx, "measurements:changed")
		}
		if res.LastScan > 0 {
			_ = db.SetSetting(a.conn, "lastFolderSyncAt", strconv.FormatInt(res.LastScan, 10))
		}
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(time.Duration(interval) * time.Second):
		}
	}
}
