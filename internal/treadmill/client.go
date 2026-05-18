package treadmill

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"tinygo.org/x/bluetooth"
)

// Standard FTMS UUIDs we care about (Bluetooth SIG assigned numbers).
var (
	uuidFitnessMachineService = bluetooth.New16BitUUID(0x1826)
	uuidTreadmillData         = bluetooth.New16BitUUID(0x2ACD)
	uuidFitnessMachineStatus  = bluetooth.New16BitUUID(0x2ADA)
	uuidTrainingStatus        = bluetooth.New16BitUUID(0x2AD3)
	uuidTreadmillFeature      = bluetooth.New16BitUUID(0x2ACC)
	uuidSupportedSpeedRange   = bluetooth.New16BitUUID(0x2AD4)
	uuidControlPoint          = bluetooth.New16BitUUID(0x2AD9)
)

// FitShow / Trcomm proprietary channel. Different OEMs use different
// short UUIDs for the same protocol; we try both at connect time.
var (
	uuidFitShowServiceA = bluetooth.New16BitUUID(0xFFC0) // Orlauf Owl
	uuidFitShowRXA      = bluetooth.New16BitUUID(0xFFC1)
	uuidFitShowTXA      = bluetooth.New16BitUUID(0xFFC2)

	uuidFitShowServiceB = bluetooth.New16BitUUID(0xFFF0) // reference (tyge68)
	uuidFitShowRXB      = bluetooth.New16BitUUID(0xFFF1)
	uuidFitShowTXB      = bluetooth.New16BitUUID(0xFFF2)
)

// Client is a single FTMS treadmill client. Not goroutine-safe across
// Connect/Disconnect — wrap calls in app-level locking if you need that.
// Per-method locking covers callback access only.
type Client struct {
	adapter *bluetooth.Adapter

	mu         sync.Mutex
	state      ConnState
	device     *bluetooth.Device
	feature    Feature
	speedRange SpeedRange

	chControl   *bluetooth.DeviceCharacteristic
	cpResponses chan controlPointResponse

	// FitShow / Trcomm proprietary channel — if present, used in preference
	// to the standard FTMS Control Point because some OEM firmware (notably
	// Orlauf Owl) declares the Control Point but always rejects writes,
	// while real control lives on FFC0.
	chFitShowTX     *bluetooth.DeviceCharacteristic
	chFitShowRX     *bluetooth.DeviceCharacteristic
	fitShowLast     FitShowStatus
	fitShowBeat     *fitshowHeartbeat
	fitShowNotifies int
	fitShowLastRaw  []byte

	// Cached read-only characteristic used for liveness checks
	// (a periodic Read() that errors out tells us the GATT session is dead).
	chHealth *bluetooth.DeviceCharacteristic

	onData    func(Data)
	onStatus  func(Status)
	onTrain   func(TrainingStatus)
	onState   func(ConnState)
}

// New returns an inactive Client. Call Enable before anything else.
func New() *Client {
	return &Client{
		adapter:     bluetooth.DefaultAdapter,
		state:       StateDisconnected,
		cpResponses: make(chan controlPointResponse, 4),
	}
}

// Enable powers up the BLE adapter. Idempotent in practice but errors are
// surfaced — on Windows this triggers WinRT initialisation.
func (c *Client) Enable() error {
	return c.adapter.Enable()
}

// OnData registers a callback invoked for every Treadmill Data notification.
// Pass nil to remove. Callbacks run on the BLE goroutine — keep them fast.
func (c *Client) OnData(fn func(Data)) {
	c.mu.Lock()
	c.onData = fn
	c.mu.Unlock()
}

// OnStatus registers a callback for Fitness Machine Status events.
func (c *Client) OnStatus(fn func(Status)) {
	c.mu.Lock()
	c.onStatus = fn
	c.mu.Unlock()
}

// OnTrainingStatus registers a callback for Training Status events.
func (c *Client) OnTrainingStatus(fn func(TrainingStatus)) {
	c.mu.Lock()
	c.onTrain = fn
	c.mu.Unlock()
}

// OnStateChange registers a callback fired whenever the connection state
// transitions. Useful for driving UI state.
func (c *Client) OnStateChange(fn func(ConnState)) {
	c.mu.Lock()
	c.onState = fn
	c.mu.Unlock()
}

// State returns the current lifecycle state.
func (c *Client) State() ConnState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

func (c *Client) setState(s ConnState) {
	c.mu.Lock()
	c.state = s
	cb := c.onState
	c.mu.Unlock()
	if cb != nil {
		cb(s)
	}
}

// Feature returns the treadmill's advertised capabilities. Valid after a
// successful Connect.
func (c *Client) Feature() Feature {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.feature
}

// SpeedRange returns the treadmill's supported speed range.
func (c *Client) SpeedRange() SpeedRange {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.speedRange
}

// Scan runs a BLE scan for the given duration and returns devices that
// advertise the Fitness Machine Service. Duplicates are de-duped by address.
func (c *Client) Scan(ctx context.Context, duration time.Duration) ([]Device, error) {
	if duration <= 0 {
		duration = 10 * time.Second
	}
	c.setState(StateScanning)
	defer func() {
		if c.State() == StateScanning {
			c.setState(StateDisconnected)
		}
	}()

	seen := make(map[string]Device)
	var seenMu sync.Mutex

	done := make(chan struct{})
	var scanErr error
	go func() {
		defer close(done)
		scanErr = c.adapter.Scan(func(_ *bluetooth.Adapter, r bluetooth.ScanResult) {
			// We don't filter by service UUID in advertising — many treadmills
			// (including Orlauf Owl / YPT chipsets) advertise just their name
			// and expose the FTMS service only after GATT discovery. The
			// Connect path verifies 0x1826 is present and surfaces a clear
			// error otherwise.
			name := r.LocalName()
			if name == "" {
				return
			}
			addr := r.Address.String()
			seenMu.Lock()
			existing, ok := seen[addr]
			if !ok || (existing.RSSI != 0 && int(r.RSSI) > existing.RSSI) {
				seen[addr] = Device{
					Address: addr,
					Name:    name,
					RSSI:    int(r.RSSI),
				}
			}
			seenMu.Unlock()
		})
	}()

	select {
	case <-time.After(duration):
	case <-ctx.Done():
	}
	_ = c.adapter.StopScan()
	<-done

	if scanErr != nil {
		return nil, fmt.Errorf("scan: %w", scanErr)
	}

	seenMu.Lock()
	out := make([]Device, 0, len(seen))
	for _, d := range seen {
		out = append(out, d)
	}
	seenMu.Unlock()
	return out, nil
}

// Connect opens a GATT session to the given address, discovers FTMS
// characteristics, reads Feature + SpeedRange, and subscribes to all
// notify-able characteristics. State becomes Connected on success.
func (c *Client) Connect(ctx context.Context, address string) error {
	switch c.State() {
	case StateConnected, StateControlled:
		// Already connected — idempotent.
		return nil
	case StateConnecting, StateScanning:
		return errors.New("treadmill: операция уже выполняется")
	}
	c.setState(StateConnecting)

	mac, err := bluetooth.ParseMAC(address)
	if err != nil {
		c.setState(StateDisconnected)
		return fmt.Errorf("parse address: %w", err)
	}
	addr := bluetooth.Address{MACAddress: bluetooth.MACAddress{MAC: mac}}

	dev, err := c.adapter.Connect(addr, bluetooth.ConnectionParams{})
	if err != nil {
		c.setState(StateDisconnected)
		return fmt.Errorf("connect: %w", err)
	}

	svcs, err := dev.DiscoverServices([]bluetooth.UUID{uuidFitnessMachineService})
	if err != nil || len(svcs) == 0 {
		_ = dev.Disconnect()
		c.setState(StateDisconnected)
		return fmt.Errorf("discover FTMS service: %w", err)
	}
	svc := svcs[0]

	chars, err := svc.DiscoverCharacteristics(nil)
	if err != nil {
		_ = dev.Disconnect()
		c.setState(StateDisconnected)
		return fmt.Errorf("discover characteristics: %w", err)
	}

	c.mu.Lock()
	c.device = &dev
	c.chControl = nil
	c.chHealth = nil
	c.mu.Unlock()

	for i := range chars {
		ch := &chars[i]
		switch ch.UUID() {
		case uuidTreadmillFeature:
			buf := make([]byte, 8)
			n, err := ch.Read(buf)
			if err == nil && n >= 8 {
				if f, perr := parseFeature(buf[:n]); perr == nil {
					c.mu.Lock()
					c.feature = f
					c.mu.Unlock()
				}
			}
			c.mu.Lock()
			c.chHealth = ch
			c.mu.Unlock()
		case uuidSupportedSpeedRange:
			buf := make([]byte, 6)
			n, err := ch.Read(buf)
			if err == nil && n >= 6 {
				if sr, perr := parseSpeedRange(buf[:n]); perr == nil {
					c.mu.Lock()
					c.speedRange = sr
					c.mu.Unlock()
				}
			}
		case uuidTreadmillData:
			_ = ch.EnableNotifications(c.handleTreadmillData)
		case uuidFitnessMachineStatus:
			_ = ch.EnableNotifications(c.handleStatus)
		case uuidTrainingStatus:
			_ = ch.EnableNotifications(c.handleTrainingStatus)
		case uuidControlPoint:
			c.mu.Lock()
			c.chControl = ch
			c.mu.Unlock()
			_ = ch.EnableNotifications(c.handleControlPointResponse)
		}
	}

	// Try to locate the proprietary FitShow / Trcomm channel as well. We
	// don't fail Connect if it's missing — many treadmills only have FTMS.
	c.discoverFitShow(&dev)

	c.setState(StateConnected)
	return nil
}

// discoverFitShow probes both known FitShow short-UUID schemes (0xFFC0 and
// 0xFFF0) and wires up TX/RX if found.
func (c *Client) discoverFitShow(dev *bluetooth.Device) {
	// 0xFFF0 first — that's the exact UUID layout the reference open-source
	// FitShow implementation targets. The Orlauf Owl exposes BOTH 0xFFC0
	// and 0xFFF0; only one is wired through to the firmware's control path,
	// and on Owl (per testing 2026-05-18) that turns out to be FFF0.
	candidates := []struct {
		svc, rx, tx bluetooth.UUID
	}{
		{uuidFitShowServiceB, uuidFitShowRXB, uuidFitShowTXB}, // 0xFFF0
		{uuidFitShowServiceA, uuidFitShowRXA, uuidFitShowTXA}, // 0xFFC0
	}
	for _, cand := range candidates {
		svcs, err := dev.DiscoverServices([]bluetooth.UUID{cand.svc})
		if err != nil || len(svcs) == 0 {
			continue
		}
		chars, err := svcs[0].DiscoverCharacteristics(nil)
		if err != nil {
			continue
		}
		var rx, tx *bluetooth.DeviceCharacteristic
		for i := range chars {
			ch := &chars[i]
			switch ch.UUID() {
			case cand.rx:
				rx = ch
			case cand.tx:
				tx = ch
			}
		}
		if rx == nil || tx == nil {
			continue
		}
		_ = rx.EnableNotifications(c.handleFitShowNotification)
		c.mu.Lock()
		c.chFitShowRX = rx
		c.chFitShowTX = tx
		c.mu.Unlock()

		// Preflight: ask the treadmill to send its capability frames. The
		// reference implementation does this immediately after connecting
		// and many firmwares require it before they'll accept control
		// commands.
		_, _ = tx.WriteWithoutResponse(fitshowFrame([]byte{fitshowOpInfo, 0x02})) // SPEED_INFO
		_, _ = tx.WriteWithoutResponse(fitshowFrame([]byte{fitshowOpInfo, 0x03})) // INCLINE_INFO
		_, _ = tx.WriteWithoutResponse(fitshowFrame([]byte{fitshowOpInfo, 0x04})) // TOTAL_INFO

		// Start the STATUS heartbeat. The proprietary protocol expects a
		// constant 200ms ping; without it, some firmwares treat the client
		// as idle and silently drop control commands.
		beat := newFitShowHeartbeat(func(b []byte) error {
			_, err := tx.WriteWithoutResponse(b)
			return err
		})
		c.mu.Lock()
		c.fitShowBeat = beat
		c.mu.Unlock()
		beat.start()
		return
	}
}

func (c *Client) handleFitShowNotification(b []byte) {
	c.mu.Lock()
	c.fitShowNotifies++
	c.fitShowLastRaw = append([]byte(nil), b...)
	c.mu.Unlock()
	st, err := parseFitShowStatus(b)
	if err != nil {
		return
	}
	c.mu.Lock()
	c.fitShowLast = st
	c.mu.Unlock()
}

// FitShowDiag returns debug counters useful when control isn't responding.
// notifies > 0 means the treadmill is talking back on FFC1; lastRaw is the
// most recent frame body (hex-print it to inspect).
func (c *Client) FitShowDiag() (notifies int, lastRaw []byte, hasTX bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.fitShowNotifies, c.fitShowLastRaw, c.chFitShowTX != nil
}

// fitShowSend writes one FitShow frame on the TX characteristic without
// waiting for a response (the channel is WRITE_NO_RESPONSE). Returns the
// underlying BLE error if the write fails.
func (c *Client) fitShowSend(frame []byte) error {
	c.mu.Lock()
	tx := c.chFitShowTX
	c.mu.Unlock()
	if tx == nil {
		return errors.New("fitshow: TX characteristic not available")
	}
	_, err := tx.WriteWithoutResponse(frame)
	return err
}

// Ping issues a Read against the cached Feature characteristic to verify
// the GATT session is still alive. After Windows lets a BLE connection
// idle, the firmware can keep the OS-level link nominally up while having
// dropped the GATT subscription — Notifications stop, but our State()
// still says "connected". A failed Read here is a reliable signal that we
// need to disconnect+reconnect.
func (c *Client) Ping() error {
	c.mu.Lock()
	ch := c.chHealth
	c.mu.Unlock()
	if ch == nil {
		return errors.New("treadmill: no health characteristic (not connected)")
	}
	buf := make([]byte, 8)
	_, err := ch.Read(buf)
	return err
}

// HasFitShow reports whether the proprietary control channel was found
// during Connect. If false, control falls back to standard FTMS.
func (c *Client) HasFitShow() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.chFitShowTX != nil
}

// FitShowLast returns the most recently parsed FitShow status frame.
func (c *Client) FitShowLast() FitShowStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.fitShowLast
}

// Disconnect terminates the GATT session. Safe to call even if already
// disconnected.
func (c *Client) Disconnect() error {
	c.mu.Lock()
	dev := c.device
	beat := c.fitShowBeat
	c.device = nil
	c.chControl = nil
	c.chFitShowTX = nil
	c.chFitShowRX = nil
	c.fitShowBeat = nil
	c.mu.Unlock()

	if beat != nil {
		beat.stop()
	}
	if dev == nil {
		c.setState(StateDisconnected)
		return nil
	}
	err := dev.Disconnect()
	c.setState(StateDisconnected)
	return err
}

// handle* are wired as notification callbacks. Errors are swallowed
// silently — a malformed frame is not actionable, but logging hooks can be
// plumbed in by app code via OnData/etc.

func (c *Client) handleTreadmillData(b []byte) {
	d, err := parseTreadmillData(b)
	if err != nil {
		return
	}
	c.mu.Lock()
	cb := c.onData
	c.mu.Unlock()
	if cb != nil {
		cb(d)
	}
}

func (c *Client) handleStatus(b []byte) {
	s, err := parseStatus(b)
	if err != nil {
		return
	}
	c.mu.Lock()
	cb := c.onStatus
	c.mu.Unlock()
	if cb != nil {
		cb(s)
	}
}

func (c *Client) handleTrainingStatus(b []byte) {
	t, err := parseTrainingStatus(b)
	if err != nil {
		return
	}
	c.mu.Lock()
	cb := c.onTrain
	c.mu.Unlock()
	if cb != nil {
		cb(t)
	}
}

func (c *Client) handleControlPointResponse(b []byte) {
	r, err := parseControlPointResponse(b)
	if err != nil {
		return
	}
	select {
	case c.cpResponses <- r:
	default:
		// drop — caller didn't wait
	}
}

// writeControl sends a Control Point command and waits for the matching
// indication response (or until ctx fires). Returns the parsed result code.
//
// The treadmill is required to indicate exactly one response per request
// (FTMS 1.0 §4.16); we drain any stale entries from the channel before
// writing, then wait for one frame back.
func (c *Client) writeControl(ctx context.Context, payload []byte) (ControlResult, error) {
	c.mu.Lock()
	ch := c.chControl
	c.mu.Unlock()
	if ch == nil {
		return 0, errors.New("treadmill: no control point (not connected, or feature missing)")
	}

	// drain stale responses
	for {
		select {
		case <-c.cpResponses:
		default:
			goto sendCommand
		}
	}
sendCommand:
	if _, err := ch.Write(payload); err != nil {
		return 0, fmt.Errorf("control write: %w", err)
	}

	timeout := time.After(3 * time.Second)
	for {
		select {
		case r := <-c.cpResponses:
			if r.RequestOp == payload[0] {
				return r.Result, nil
			}
		case <-timeout:
			return 0, errors.New("control: response timeout")
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
}

// RequestControl asks the treadmill to grant write access. Behaviour depends
// on which control channel is in use:
//
//   - FitShow: no-op (the proprietary protocol has no notion of permission);
//     state transitions to Controlled immediately.
//   - FTMS: writes the standard 0x00 RequestControl command and waits for
//     the indication response.
func (c *Client) RequestControl(ctx context.Context) error {
	if c.HasFitShow() {
		c.setState(StateControlled)
		return nil
	}
	r, err := c.writeControl(ctx, encodeRequestControl())
	if err != nil {
		return err
	}
	if !r.OK() {
		return fmt.Errorf("request control: %s", r)
	}
	c.setState(StateControlled)
	return nil
}

// Reset clears the treadmill's session state. FTMS-only.
func (c *Client) Reset(ctx context.Context) error {
	return c.doControl(ctx, "reset", encodeReset())
}

// Start (or resume) the belt. Uses the FitShow channel if present, otherwise
// the standard FTMS Start opcode.
func (c *Client) Start(ctx context.Context) error {
	if c.HasFitShow() {
		if err := c.fitShowSend(fitshowEncodeStart()); err != nil {
			return fmt.Errorf("start: %w", err)
		}
		return nil
	}
	return c.doControl(ctx, "start", encodeStart())
}

// Stop the belt (full stop). Uses FitShow if present.
func (c *Client) Stop(ctx context.Context) error {
	if c.HasFitShow() {
		if err := c.fitShowSend(fitshowEncodeStop()); err != nil {
			return fmt.Errorf("stop: %w", err)
		}
		return nil
	}
	return c.doControl(ctx, "stop", encodeStop())
}

// Pause the belt.
func (c *Client) Pause(ctx context.Context) error {
	return c.doControl(ctx, "pause", encodePause())
}

// SetTargetSpeed sets the belt to the given speed in km/h. Uses FitShow
// if present, otherwise the FTMS SetTargetSpeed opcode. The treadmill
// clamps / rejects if outside its supported range.
func (c *Client) SetTargetSpeed(ctx context.Context, kmh float64) error {
	if c.HasFitShow() {
		frame, err := fitshowEncodeSetSpeed(kmh, 0)
		if err != nil {
			return err
		}
		if err := c.fitShowSend(frame); err != nil {
			return fmt.Errorf("set target speed: %w", err)
		}
		return nil
	}
	payload, err := encodeSetTargetSpeed(kmh)
	if err != nil {
		return err
	}
	return c.doControl(ctx, "set target speed", payload)
}

// SetTargetDistance arms a distance target (meters); treadmill auto-stops
// when reached. Requires TargetedDistanceSupported.
func (c *Client) SetTargetDistance(ctx context.Context, meters uint32) error {
	payload, err := encodeSetTargetDistance(meters)
	if err != nil {
		return err
	}
	return c.doControl(ctx, "set target distance", payload)
}

// SetTargetTime arms a time target (seconds); treadmill auto-stops when
// reached. Requires TargetedTrainingTimeSupported.
func (c *Client) SetTargetTime(ctx context.Context, seconds uint16) error {
	return c.doControl(ctx, "set target time", encodeSetTargetTime(seconds))
}

func (c *Client) doControl(ctx context.Context, label string, payload []byte) error {
	r, err := c.writeControl(ctx, payload)
	if err != nil {
		return fmt.Errorf("%s: %w", label, err)
	}
	if !r.OK() {
		return fmt.Errorf("%s: %s", label, r)
	}
	return nil
}

// Segment is one step of a workout program: hold the given speed for the
// given duration. Use with RunProgram.
type Segment struct {
	SpeedKmh float64
	Duration time.Duration
}

// RunProgram drives a sequence of speed/duration segments. Caller must
// already have requested control (RequestControl) and ideally have started
// the belt (Start). The program calls SetTargetSpeed at each step and
// sleeps for Duration; the caller can cancel via ctx.
//
// On cancellation the belt is *not* automatically stopped — that's a
// policy decision for app-level code (you might want to keep it running
// after a UI-side cancel). Call Stop explicitly if you need that.
func (c *Client) RunProgram(ctx context.Context, segments []Segment) error {
	if c.State() != StateControlled {
		return errors.New("treadmill: RequestControl first")
	}
	for i, seg := range segments {
		if err := c.SetTargetSpeed(ctx, seg.SpeedKmh); err != nil {
			return fmt.Errorf("segment %d: %w", i, err)
		}
		select {
		case <-time.After(seg.Duration):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}
