package app

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"weight-tracker/internal/db"
	"weight-tracker/internal/treadmill"
)

// BLE-related fields live in package-level vars (one App instance ever).
var (
	bleClient   *treadmill.Client
	bleMu       sync.Mutex
	bleLastData treadmill.Data
	bleHasData  bool

	// Auto-recording state. We watch the FTMS data stream and persist
	// sessions into treadmill_sessions automatically when the belt moves.
	activeSessionID     int64
	activeStartedAt     time.Time
	activeBaselineSpeed float64 // quantized km/h that opened the session
	distanceBaselineM   uint32
	lastNonZeroSpeedAt  time.Time
)

const (
	settingKeyTreadmillAddress = "bleTreadmillAddress"
	autoRecordSilenceTimeout   = 30 * time.Second
	// Speed is bucketed in 0.5 km/h steps (typical treadmill increment).
	// A session rolls over when the bucket changes AND the current session
	// has been running at least minSessionDuration — the duration check
	// absorbs ramp-up jitter (when target=6 km/h the belt walks 4.0→4.5→
	// 5.0→5.5→6.0 over a couple of seconds; without the duration floor
	// we'd create five sessions instead of one).
	speedQuantumKmh    = 0.5
	minSessionDuration = 5 * time.Second
	// Anything below this is treated as "not running" — covers the cool-
	// down ramp the belt does after the user presses Stop on the console
	// (5 → 4 → 3 → 2 → 1 → 0 over several seconds).
	runningSpeedFloorKmh = 0.5
)

func quantizeSpeed(s float64) float64 {
	if s <= 0 {
		return 0
	}
	return math.Floor(s/speedQuantumKmh) * speedQuantumKmh
}

// TreadmillBLEDevice mirrors treadmill.Device for the frontend.
type TreadmillBLEDevice struct {
	Address string `json:"address"`
	Name    string `json:"name"`
	RSSI    int    `json:"rssi"`
}

// TreadmillBLESnapshot is what the frontend renders. Live stats come from
// the FTMS read pipeline; Recording / SessionSeconds describe whether
// auto-record is currently capturing the activity.
type TreadmillBLESnapshot struct {
	State          string  `json:"state"`
	DeviceAddress  string  `json:"deviceAddress"`
	HasData        bool    `json:"hasData"`
	InstantSpeed   float64 `json:"instantSpeed"`
	TotalDistance  uint32  `json:"totalDistance"`
	ElapsedSeconds uint16  `json:"elapsedSeconds"`

	Recording      bool  `json:"recording"`
	SessionID      int64 `json:"sessionId"`
	SessionSeconds int   `json:"sessionSeconds"`
}

// initTreadmillBLE is called from Startup in a goroutine.
func (a *App) initTreadmillBLE() {
	bleClient = treadmill.New()
	if err := bleClient.Enable(); err != nil {
		runtime.LogWarningf(a.ctx, "treadmill BLE: enable failed: %v", err)
		return
	}

	bleClient.OnData(a.onBLEData)
	bleClient.OnStateChange(a.onBLEStateChange)
	bleClient.OnStatus(a.onBLEStatus)

	// 500ms UI snapshot pump (drives the live "session seconds" counter
	// even between BLE notifications).
	go a.treadmillSnapshotLoop()
	// Background watcher: closes the active session after 30s of silence.
	go a.treadmillSilenceWatcher()
	// Background liveness check: pings the GATT session every 15s and
	// reconnects if the link has zombied (the OS keeps the connection
	// nominally up while the firmware has dropped notifications).
	go a.treadmillHealthLoop()

	if a.conn == nil {
		return
	}
	addr := db.GetSetting(a.conn, settingKeyTreadmillAddress, "")
	if addr == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := bleClient.Connect(ctx, addr); err != nil {
			runtime.LogInfof(a.ctx, "treadmill BLE: auto-reconnect to %s failed: %v", addr, err)
		}
	}()
}

func (a *App) onBLEData(d treadmill.Data) {
	bleMu.Lock()
	bleLastData = d
	bleHasData = true
	bleMu.Unlock()

	a.autoRecord(d)

	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "treadmill:data", a.snapshotLocked())
	}
}

func (a *App) onBLEStateChange(treadmill.ConnState) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "treadmill:state", a.snapshotLocked())
	}
}

// onBLEStatus closes the active session immediately when the treadmill
// emits a Stop event (the user pressed Stop on the console). Without this
// we wait for the silence watchdog, which counts the cool-down ramp as
// running.
func (a *App) onBLEStatus(s treadmill.Status) {
	if s.Op != treadmill.StatusStoppedByUser && s.Op != treadmill.StatusStoppedBySafetyKey && s.Op != treadmill.StatusReset {
		return
	}
	bleMu.Lock()
	id := activeSessionID
	bleMu.Unlock()
	if id == 0 || a.conn == nil {
		return
	}
	if _, err := db.StopTreadmill(a.conn); err != nil {
		runtime.LogErrorf(a.ctx, "auto-record stop via status: %v", err)
		return
	}
	bleMu.Lock()
	activeSessionID = 0
	activeBaselineSpeed = 0
	distanceBaselineM = 0
	bleMu.Unlock()
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "measurements:changed")
	}
}

// autoRecord drives the persistent recording state machine off the BLE data
// stream:
//
//   - First non-zero packet opens a new row in treadmill_sessions, stamped
//     with the quantized speed (rounded down to 0.5 km/h buckets).
//   - As more packets come in, we update the row's distance and refresh
//     speed to the quantized current reading.
//   - When the quantized speed bucket changes AND the current session has
//     been running ≥5s, we close the row and open a new one. The duration
//     check absorbs ramp-up jitter so going from 0 to a 6 km/h target
//     doesn't produce 5 mini-sessions.
//   - The silence watcher closes the row after 30s of zero-speed.
//
// totalDistance from FTMS is the treadmill's running counter since the
// belt started; we snapshot it on each session open so our session
// distance is relative to *our* start.
func (a *App) autoRecord(d treadmill.Data) {
	if a.conn == nil || !d.HasInstantSpeed {
		return
	}
	if db.GetSetting(a.conn, "treadmillTrackingMode", "auto") != "auto" {
		return
	}
	raw := d.InstantSpeed
	quantized := quantizeSpeed(raw)

	bleMu.Lock()
	if raw >= runningSpeedFloorKmh {
		lastNonZeroSpeedAt = time.Now()
	}
	sessionID := activeSessionID
	baseline := activeBaselineSpeed
	started := activeStartedAt
	bleMu.Unlock()

	if sessionID == 0 {
		if quantized <= 0 {
			return
		}
		a.openAutoSession(quantized, d)
		return
	}

	// Roll over to a new session if the speed bucket changed AND the
	// current session has been on long enough that this isn't ramp-up
	// jitter.
	if quantized > 0 && quantized != baseline && time.Since(started) >= minSessionDuration {
		if _, err := db.StopTreadmill(a.conn); err != nil {
			runtime.LogErrorf(a.ctx, "auto-record rollover stop: %v", err)
		}
		bleMu.Lock()
		activeSessionID = 0
		distanceBaselineM = 0
		bleMu.Unlock()
		a.openAutoSession(quantized, d)
		return
	}

	// Stay on the current session: update distance and refresh the speed
	// column to the latest quantized reading. Skip the write while the belt
	// is paused (raw == 0) — leaves the last speed in place instead of
	// overwriting with 0.
	if raw <= 0 {
		return
	}
	bleMu.Lock()
	id := activeSessionID
	base := distanceBaselineM
	bleMu.Unlock()
	var distM int
	if d.HasTotalDistance && d.TotalDistance >= base {
		distM = int(d.TotalDistance - base)
	}
	if err := db.UpdateTreadmillProgress(a.conn, id, quantized, distM); err != nil {
		runtime.LogErrorf(a.ctx, "auto-record update: %v", err)
	}
}

// openAutoSession creates a new treadmill_sessions row and primes the
// in-memory state.
func (a *App) openAutoSession(quantizedSpeed float64, d treadmill.Data) {
	sess, err := db.StartTreadmill(a.conn, quantizedSpeed)
	if err != nil {
		runtime.LogErrorf(a.ctx, "auto-record start: %v", err)
		return
	}
	bleMu.Lock()
	activeSessionID = sess.ID
	activeStartedAt = time.Unix(sess.StartAt, 0)
	activeBaselineSpeed = quantizedSpeed
	if d.HasTotalDistance {
		distanceBaselineM = d.TotalDistance
	} else {
		distanceBaselineM = 0
	}
	bleMu.Unlock()
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "measurements:changed")
	}
}

func (a *App) treadmillSilenceWatcher() {
	for {
		time.Sleep(2 * time.Second)
		if a.ctx == nil {
			continue
		}
		select {
		case <-a.ctx.Done():
			return
		default:
		}

		bleMu.Lock()
		id := activeSessionID
		last := lastNonZeroSpeedAt
		bleMu.Unlock()
		if id == 0 || last.IsZero() {
			continue
		}
		if time.Since(last) < autoRecordSilenceTimeout {
			continue
		}
		// Close the session at the moment of the last non-zero data frame
		// — that's the real end of the workout. The 30s gap between then
		// and now is silence, not running.
		if _, err := db.StopTreadmillAt(a.conn, last.Unix()); err != nil {
			runtime.LogErrorf(a.ctx, "auto-record stop: %v", err)
			continue
		}
		bleMu.Lock()
		activeSessionID = 0
		activeBaselineSpeed = 0
		distanceBaselineM = 0
		bleMu.Unlock()
		runtime.LogInfof(a.ctx, "auto-record: session closed after silence")
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "measurements:changed")
		}
	}
}

func (a *App) snapshotLocked() TreadmillBLESnapshot {
	bleMu.Lock()
	defer bleMu.Unlock()
	snap := TreadmillBLESnapshot{
		State:   treadmill.StateDisconnected.String(),
		HasData: bleHasData,
	}
	if bleClient != nil {
		snap.State = bleClient.State().String()
	}
	if a.conn != nil {
		snap.DeviceAddress = db.GetSetting(a.conn, settingKeyTreadmillAddress, "")
	}
	if bleHasData {
		snap.InstantSpeed = bleLastData.InstantSpeed
		snap.TotalDistance = bleLastData.TotalDistance
		snap.ElapsedSeconds = bleLastData.ElapsedTime
	}
	if activeSessionID != 0 {
		snap.Recording = true
		snap.SessionID = activeSessionID
		if !activeStartedAt.IsZero() {
			snap.SessionSeconds = int(time.Since(activeStartedAt).Seconds())
		}
	}
	return snap
}

func (a *App) treadmillHealthLoop() {
	for {
		time.Sleep(15 * time.Second)
		if a.ctx == nil {
			continue
		}
		select {
		case <-a.ctx.Done():
			return
		default:
		}
		if bleClient == nil {
			continue
		}
		st := bleClient.State()
		if st != treadmill.StateConnected && st != treadmill.StateControlled {
			continue
		}
		if err := bleClient.Ping(); err == nil {
			continue
		}
		// GATT session is dead. Disconnect cleanly, then reconnect to the
		// last-known address. Notifications get re-subscribed in Connect.
		runtime.LogInfof(a.ctx, "treadmill BLE: ping failed, reconnecting")
		addr := db.GetSetting(a.conn, settingKeyTreadmillAddress, "")
		_ = bleClient.Disconnect()
		if addr == "" {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		err := bleClient.Connect(ctx, addr)
		cancel()
		if err != nil {
			runtime.LogInfof(a.ctx, "treadmill BLE: auto-reconnect failed: %v", err)
		}
	}
}

func (a *App) treadmillSnapshotLoop() {
	for {
		time.Sleep(500 * time.Millisecond)
		if a.ctx == nil {
			continue
		}
		select {
		case <-a.ctx.Done():
			return
		default:
		}
		runtime.EventsEmit(a.ctx, "treadmill:data", a.snapshotLocked())
	}
}

// TreadmillBLESnapshotNow returns the current state.
func (a *App) TreadmillBLESnapshotNow() TreadmillBLESnapshot {
	return a.snapshotLocked()
}

// TreadmillBLEScan returns BLE devices found within ~10 seconds.
func (a *App) TreadmillBLEScan() ([]TreadmillBLEDevice, error) {
	if bleClient == nil {
		return nil, errors.New("BLE-адаптер недоступен")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	devs, err := bleClient.Scan(ctx, 10*time.Second)
	if err != nil {
		return nil, err
	}
	out := make([]TreadmillBLEDevice, 0, len(devs))
	for _, d := range devs {
		out = append(out, TreadmillBLEDevice{Address: d.Address, Name: d.Name, RSSI: d.RSSI})
	}
	return out, nil
}

// TreadmillBLEConnect opens a GATT session and persists the address.
func (a *App) TreadmillBLEConnect(address string) error {
	if bleClient == nil {
		return errors.New("BLE-адаптер недоступен")
	}
	if address == "" {
		return errors.New("адрес устройства не указан")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := bleClient.Connect(ctx, address); err != nil {
		return err
	}
	if a.conn != nil {
		_ = db.SetSetting(a.conn, settingKeyTreadmillAddress, address)
	}
	return nil
}

// TreadmillBLEDisconnect closes the GATT session. Does NOT clear the saved
// address — next launch will auto-reconnect.
func (a *App) TreadmillBLEDisconnect() error {
	if bleClient == nil {
		return nil
	}
	return bleClient.Disconnect()
}

// TreadmillBLEForget disconnects and clears the saved address.
func (a *App) TreadmillBLEForget() error {
	if bleClient != nil {
		_ = bleClient.Disconnect()
	}
	if a.conn != nil {
		_ = db.SetSetting(a.conn, settingKeyTreadmillAddress, "")
	}
	return nil
}
