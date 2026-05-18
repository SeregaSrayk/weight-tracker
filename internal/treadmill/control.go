package treadmill

import (
	"encoding/binary"
	"errors"
)

// Control Point opcodes (FTMS 1.0 §4.16.1).
const (
	opRequestControl     = 0x00
	opReset              = 0x01
	opSetTargetSpeed     = 0x02
	opSetTargetIncline   = 0x03
	opSetTargetHR        = 0x05
	opStartOrResume      = 0x07
	opStopOrPause        = 0x08
	opSetTargetDistance  = 0x0B
	opSetTargetTime      = 0x0C
	opResponseCode       = 0x80
)

// Stop / Pause parameter (FTMS 1.0 §4.16.2.7).
const (
	stopParamStop  = 0x01
	stopParamPause = 0x02
)

// encode* helpers build the raw byte payload for the Control Point.
// All multi-byte fields are little-endian.

func encodeRequestControl() []byte { return []byte{opRequestControl} }
func encodeReset() []byte          { return []byte{opReset} }
func encodeStart() []byte          { return []byte{opStartOrResume} }
func encodeStop() []byte           { return []byte{opStopOrPause, stopParamStop} }
func encodePause() []byte          { return []byte{opStopOrPause, stopParamPause} }

// encodeSetTargetSpeed: opcode + uint16 (km/h * 100).
func encodeSetTargetSpeed(kmh float64) ([]byte, error) {
	v := int(kmh*100 + 0.5)
	if v < 0 || v > 0xFFFF {
		return nil, errors.New("target speed out of range")
	}
	out := make([]byte, 3)
	out[0] = opSetTargetSpeed
	binary.LittleEndian.PutUint16(out[1:], uint16(v))
	return out, nil
}

// encodeSetTargetDistance: opcode + uint24 meters.
func encodeSetTargetDistance(meters uint32) ([]byte, error) {
	if meters > 0xFFFFFF {
		return nil, errors.New("target distance out of range")
	}
	return []byte{
		opSetTargetDistance,
		byte(meters),
		byte(meters >> 8),
		byte(meters >> 16),
	}, nil
}

// encodeSetTargetTime: opcode + uint16 seconds.
func encodeSetTargetTime(seconds uint16) []byte {
	out := make([]byte, 3)
	out[0] = opSetTargetTime
	binary.LittleEndian.PutUint16(out[1:], seconds)
	return out
}

// controlPointResponse is what we get back via the Control Point INDICATE
// after sending a command. Layout: 0x80 | request opcode | result code | ...
type controlPointResponse struct {
	RequestOp uint8
	Result    ControlResult
	// Body is the optional response value (e.g. Spin Down values). Unused
	// for our commands but kept for completeness.
	Body []byte
}

func parseControlPointResponse(b []byte) (controlPointResponse, error) {
	if len(b) < 3 || b[0] != opResponseCode {
		return controlPointResponse{}, errors.New("control point: not a response indication")
	}
	r := controlPointResponse{
		RequestOp: b[1],
		Result:    ControlResult(b[2]),
	}
	if len(b) > 3 {
		r.Body = append([]byte(nil), b[3:]...)
	}
	return r, nil
}
