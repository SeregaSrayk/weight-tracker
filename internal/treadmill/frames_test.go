package treadmill

import "testing"

// Hand-crafted Treadmill Data: flags=0b00000100 (distance present, speed
// present because bit 0 is inverted), instant speed = 5.50 km/h (550),
// total distance = 1234 m.
func TestParseTreadmillData_SpeedAndDistance(t *testing.T) {
	frame := []byte{
		0x04, 0x00, // flags: bit 2 set (Total Distance Present)
		0x26, 0x02, // instant speed = 0x0226 = 550 → 5.50 km/h
		0xD2, 0x04, 0x00, // distance uint24 little-endian = 1234
	}
	d, err := parseTreadmillData(frame)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if !d.HasInstantSpeed || d.InstantSpeed != 5.50 {
		t.Errorf("speed: want 5.50, got %v (has=%v)", d.InstantSpeed, d.HasInstantSpeed)
	}
	if !d.HasTotalDistance || d.TotalDistance != 1234 {
		t.Errorf("distance: want 1234, got %v", d.TotalDistance)
	}
	if d.HasAverageSpeed {
		t.Errorf("avg speed should be absent")
	}
}

// More Data: bit 0 set → instant speed NOT present.
func TestParseTreadmillData_MoreDataBit(t *testing.T) {
	frame := []byte{
		0x01, 0x04, // bit 0 set (no instant speed), bit 10 set (elapsed time)
		0x3C, 0x00, // elapsed time = 60s
	}
	d, err := parseTreadmillData(frame)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if d.HasInstantSpeed {
		t.Errorf("instant speed should be absent (bit 0 set)")
	}
	if !d.HasElapsedTime || d.ElapsedTime != 60 {
		t.Errorf("elapsed: want 60, got %v", d.ElapsedTime)
	}
}

func TestParseStatus_TargetSpeedChanged(t *testing.T) {
	// opcode 0x05 + uint16 LE = 600 (6.00 km/h)
	s, err := parseStatus([]byte{0x05, 0x58, 0x02})
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if s.Op != StatusTargetSpeedChanged {
		t.Errorf("op: want 0x05, got 0x%02X", s.Op)
	}
	if s.SpeedKmh != 6.00 {
		t.Errorf("speed: want 6.00, got %v", s.SpeedKmh)
	}
}

func TestParseFeature_SpeedTargetSupport(t *testing.T) {
	// All zero FM features, target bit 0 (speed target) set → byte 4 = 0x01.
	b := []byte{0, 0, 0, 0, 0x01, 0, 0, 0}
	f, err := parseFeature(b)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if !f.SpeedTargetSettingSupported {
		t.Errorf("expected SpeedTargetSettingSupported = true")
	}
	if f.InclinationTargetSettingSupported {
		t.Errorf("expected InclinationTargetSettingSupported = false")
	}
}

func TestParseSpeedRange(t *testing.T) {
	// min 100 (1.00 km/h), max 1200 (12.00 km/h), inc 10 (0.10 km/h)
	b := []byte{0x64, 0x00, 0xB0, 0x04, 0x0A, 0x00}
	sr, err := parseSpeedRange(b)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if sr.Min != 1.00 || sr.Max != 12.00 || sr.Increment != 0.10 {
		t.Errorf("got %+v, want {1.00, 12.00, 0.10}", sr)
	}
}

func TestEncodeSetTargetSpeed(t *testing.T) {
	got, err := encodeSetTargetSpeed(5.5)
	if err != nil {
		t.Fatalf("encode error: %v", err)
	}
	want := []byte{0x02, 0x26, 0x02} // opcode 0x02, value 550 LE
	if len(got) != len(want) {
		t.Fatalf("len: want %d, got %d", len(want), len(got))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("byte %d: want 0x%02X, got 0x%02X", i, want[i], got[i])
		}
	}
}

func TestEncodeSetTargetDistance(t *testing.T) {
	got, err := encodeSetTargetDistance(1000)
	if err != nil {
		t.Fatalf("encode error: %v", err)
	}
	want := []byte{0x0B, 0xE8, 0x03, 0x00}
	if len(got) != len(want) {
		t.Fatalf("len: want %d, got %d", len(want), len(got))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("byte %d: want 0x%02X, got 0x%02X", i, want[i], got[i])
		}
	}
}

func TestParseControlPointResponse(t *testing.T) {
	// 0x80 | op 0x02 (set target speed) | result 0x01 (success)
	r, err := parseControlPointResponse([]byte{0x80, 0x02, 0x01})
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if !r.Result.OK() {
		t.Errorf("want success, got %s", r.Result)
	}
	if r.RequestOp != 0x02 {
		t.Errorf("RequestOp: want 0x02, got 0x%02X", r.RequestOp)
	}
}

func TestFitShowFraming(t *testing.T) {
	frame := fitshowEncodeStart()
	want := []byte{0x02, 0x53, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x52, 0x03}
	// checksum = XOR of 0x53^0x01^0^0^0^0^0^0 = 0x52
	if len(frame) != len(want) {
		t.Fatalf("len: want %d, got %d (%x)", len(want), len(frame), frame)
	}
	for i := range want {
		if frame[i] != want[i] {
			t.Errorf("byte %d: want 0x%02X, got 0x%02X", i, want[i], frame[i])
		}
	}
}

func TestFitShowStop(t *testing.T) {
	frame := fitshowEncodeStop()
	// payload 0x53 0x03, checksum 0x53^0x03 = 0x50
	want := []byte{0x02, 0x53, 0x03, 0x50, 0x03}
	if len(frame) != len(want) {
		t.Fatalf("len mismatch: %x", frame)
	}
	for i := range want {
		if frame[i] != want[i] {
			t.Errorf("byte %d: want 0x%02X, got 0x%02X", i, want[i], frame[i])
		}
	}
}

func TestFitShowSetSpeed(t *testing.T) {
	frame, err := fitshowEncodeSetSpeed(5.5, 0)
	if err != nil {
		t.Fatalf("encode error: %v", err)
	}
	// payload 0x53 0x02 0x37 (55) 0x00, checksum 0x53^0x02^0x37^0x00 = 0x66
	want := []byte{0x02, 0x53, 0x02, 0x37, 0x00, 0x66, 0x03}
	if len(frame) != len(want) {
		t.Fatalf("len mismatch: %x", frame)
	}
	for i := range want {
		if frame[i] != want[i] {
			t.Errorf("byte %d: want 0x%02X, got 0x%02X", i, want[i], frame[i])
		}
	}
}
