package treadmill

import (
	"errors"
	"sync"
	"time"
)

// Trcomm "FitShow" proprietary BLE protocol. Documented (and verified
// against tyge68/fitshow-treadmill on GitHub) for Trcomm-family OEM
// modules. On Orlauf Owl the topology is:
//
//	Service                  0xFFC0
//	Notify (RX)              0xFFC1
//	Write-without-response   0xFFC2
//
// Other vendors of the same chipset use 0xFFF0/0xFFF1/0xFFF2. We try both
// at connect time.
//
// Packet framing: 0x02 | opcode | params... | checksum | 0x03
// Checksum = XOR of every byte after SOH (i.e. opcode + params).

const (
	fitshowSOH byte = 0x02
	fitshowEOT byte = 0x03

	fitshowOpStatus   byte = 0x51 // STATUS poll
	fitshowOpControl  byte = 0x53 // START / SET / STOP umbrella
	fitshowOpInfo     byte = 0x50 // SPEED_INFO / INCLINE_INFO / TOTAL_INFO
	fitshowOpData     byte = 0x52 // SPORT_DATA

	fitshowCtrlStart byte = 0x01
	fitshowCtrlSet   byte = 0x02 // params: speed*10, incline
	fitshowCtrlStop  byte = 0x03
)

// FitShowState is the high-level state decoded from incoming Status frames.
type FitShowState int

const (
	FitShowUnknown FitShowState = iota
	FitShowStopped
	FitShowStarting
	FitShowRunning
)

func (s FitShowState) String() string {
	switch s {
	case FitShowStopped:
		return "stopped"
	case FitShowStarting:
		return "starting"
	case FitShowRunning:
		return "running"
	default:
		return "unknown"
	}
}

// FitShowStatus carries the parsed STATUS reply.
type FitShowStatus struct {
	State        FitShowState
	CurrentSpeed float64 // km/h, valid in Running state
	CurrentIncl  uint8   // %
}

// fitshowFrame wraps payload in SOH + checksum + EOT.
// payload must start with the opcode byte.
func fitshowFrame(payload []byte) []byte {
	out := make([]byte, 0, len(payload)+3)
	out = append(out, fitshowSOH)
	out = append(out, payload...)
	var csum byte
	for _, b := range payload {
		csum ^= b
	}
	out = append(out, csum)
	out = append(out, fitshowEOT)
	return out
}

func fitshowEncodeStart() []byte {
	return fitshowFrame([]byte{fitshowOpControl, fitshowCtrlStart, 0, 0, 0, 0, 0, 0})
}

func fitshowEncodeStop() []byte {
	return fitshowFrame([]byte{fitshowOpControl, fitshowCtrlStop})
}

// fitshowEncodeSetSpeed: speed is km/h, incline is %.
// On a no-incline unit, pass 0 for incline.
func fitshowEncodeSetSpeed(speedKmh float64, inclinePct uint8) ([]byte, error) {
	v := int(speedKmh*10 + 0.5)
	if v < 0 || v > 0xFF {
		return nil, errors.New("fitshow: speed*10 out of byte range (0-25.5 km/h)")
	}
	return fitshowFrame([]byte{fitshowOpControl, fitshowCtrlSet, byte(v), inclinePct}), nil
}

func fitshowEncodeStatus() []byte {
	return fitshowFrame([]byte{fitshowOpStatus})
}

// parseFitShowStatus decodes a STATUS reply.
//
// Reply envelope: 0x02 | opcode-echo | ... | csum | 0x03.
//
// Per reference impl (tyge68/fitshow-treadmill, BTService.js):
//   - len == 5 and payload[2]==0x00, payload[3]==0x51 → Stopped
//   - 5 < len < 17                                   → Starting
//   - len == 17                                      → Running, with
//     payload[3] = speed*10, payload[4] = incline%
//
// payload[i] indexes are into the full received buffer (including SOH).
func parseFitShowStatus(b []byte) (FitShowStatus, error) {
	if len(b) < 2 || b[0] != fitshowSOH || b[len(b)-1] != fitshowEOT {
		return FitShowStatus{}, errors.New("fitshow: bad envelope")
	}
	n := len(b)
	switch {
	case n == 5 && b[2] == 0x00 && b[3] == fitshowOpStatus:
		return FitShowStatus{State: FitShowStopped}, nil
	case n > 5 && n < 17:
		return FitShowStatus{State: FitShowStarting}, nil
	case n == 17:
		return FitShowStatus{
			State:        FitShowRunning,
			CurrentSpeed: float64(b[3]) / 10,
			CurrentIncl:  b[4],
		}, nil
	}
	return FitShowStatus{State: FitShowUnknown}, nil
}

// fitshowHeartbeat polls STATUS every 200 ms while running. Stopped by
// closing the done channel.
type fitshowHeartbeat struct {
	send func([]byte) error
	done chan struct{}
	mu   sync.Mutex
	on   bool
}

func newFitShowHeartbeat(send func([]byte) error) *fitshowHeartbeat {
	return &fitshowHeartbeat{send: send, done: make(chan struct{})}
}

func (h *fitshowHeartbeat) start() {
	h.mu.Lock()
	if h.on {
		h.mu.Unlock()
		return
	}
	h.on = true
	h.mu.Unlock()
	go func() {
		t := time.NewTicker(200 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-h.done:
				return
			case <-t.C:
				_ = h.send(fitshowEncodeStatus())
			}
		}
	}()
}

func (h *fitshowHeartbeat) stop() {
	h.mu.Lock()
	if !h.on {
		h.mu.Unlock()
		return
	}
	h.on = false
	close(h.done)
	h.done = make(chan struct{})
	h.mu.Unlock()
}
