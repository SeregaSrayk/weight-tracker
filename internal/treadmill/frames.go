package treadmill

import (
	"encoding/binary"
	"errors"
	"time"
)

// parseTreadmillData decodes one 0x2ACD notification payload.
//
// Frame layout (FTMS 1.0 §4.7): 16-bit little-endian flags followed by
// fields in fixed order, each present iff its flag bit is set.
//
// Gotcha: the Instantaneous Speed field is present iff bit 0 of flags is
// CLEAR (inverted vs every other flag in the spec).
func parseTreadmillData(b []byte) (Data, error) {
	if len(b) < 2 {
		return Data{}, errors.New("treadmill data: short frame")
	}
	flags := binary.LittleEndian.Uint16(b[0:2])
	p := b[2:]
	d := Data{Received: time.Now()}

	read16 := func() (uint16, bool) {
		if len(p) < 2 {
			return 0, false
		}
		v := binary.LittleEndian.Uint16(p[:2])
		p = p[2:]
		return v, true
	}
	read24 := func() (uint32, bool) {
		if len(p) < 3 {
			return 0, false
		}
		v := uint32(p[0]) | uint32(p[1])<<8 | uint32(p[2])<<16
		p = p[3:]
		return v, true
	}
	read8 := func() (uint8, bool) {
		if len(p) < 1 {
			return 0, false
		}
		v := p[0]
		p = p[1:]
		return v, true
	}
	readS16 := func() (int16, bool) {
		v, ok := read16()
		return int16(v), ok
	}

	// bit 0 inverted: 0 = present, 1 = absent (More Data)
	if flags&0x0001 == 0 {
		v, ok := read16()
		if !ok {
			return d, errors.New("treadmill data: missing instant speed")
		}
		d.InstantSpeed = float64(v) / 100
		d.HasInstantSpeed = true
	}
	if flags&0x0002 != 0 {
		v, ok := read16()
		if !ok {
			return d, errors.New("treadmill data: missing average speed")
		}
		d.AverageSpeed = float64(v) / 100
		d.HasAverageSpeed = true
	}
	if flags&0x0004 != 0 {
		v, ok := read24()
		if !ok {
			return d, errors.New("treadmill data: missing total distance")
		}
		d.TotalDistance = v
		d.HasTotalDistance = true
	}
	if flags&0x0008 != 0 {
		inc, ok1 := readS16()
		ang, ok2 := readS16()
		if !ok1 || !ok2 {
			return d, errors.New("treadmill data: missing inclination/ramp")
		}
		d.Inclination = float64(inc) / 10
		d.RampAngle = float64(ang) / 10
		d.HasInclination = true
	}
	if flags&0x0010 != 0 {
		pos, ok1 := read16()
		neg, ok2 := read16()
		if !ok1 || !ok2 {
			return d, errors.New("treadmill data: missing elevation gain")
		}
		d.PositiveElevationGain = float64(pos) / 10
		d.NegativeElevationGain = float64(neg) / 10
		d.HasElevationGain = true
	}
	if flags&0x0020 != 0 {
		v, ok := read8()
		if !ok {
			return d, errors.New("treadmill data: missing instant pace")
		}
		d.InstantPace = float64(v) / 10
		d.HasInstantPace = true
	}
	if flags&0x0040 != 0 {
		v, ok := read8()
		if !ok {
			return d, errors.New("treadmill data: missing average pace")
		}
		d.AveragePace = float64(v) / 10
		d.HasAveragePace = true
	}
	if flags&0x0080 != 0 {
		te, ok1 := read16()
		eph, ok2 := read16()
		epm, ok3 := read8()
		if !ok1 || !ok2 || !ok3 {
			return d, errors.New("treadmill data: missing expended energy")
		}
		d.TotalEnergy = te
		d.EnergyPerHour = eph
		d.EnergyPerMinute = epm
		d.HasExpendedEnergy = true
	}
	if flags&0x0100 != 0 {
		v, ok := read8()
		if !ok {
			return d, errors.New("treadmill data: missing heart rate")
		}
		d.HeartRate = v
		d.HasHeartRate = true
	}
	if flags&0x0200 != 0 {
		v, ok := read8()
		if !ok {
			return d, errors.New("treadmill data: missing MET")
		}
		d.MetabolicEquivalent = float64(v) / 10
		d.HasMetabolicEquivalent = true
	}
	if flags&0x0400 != 0 {
		v, ok := read16()
		if !ok {
			return d, errors.New("treadmill data: missing elapsed time")
		}
		d.ElapsedTime = v
		d.HasElapsedTime = true
	}
	if flags&0x0800 != 0 {
		v, ok := read16()
		if !ok {
			return d, errors.New("treadmill data: missing remaining time")
		}
		d.RemainingTime = v
		d.HasRemainingTime = true
	}
	return d, nil
}

// parseStatus decodes a 0x2ADA Fitness Machine Status payload.
// The frame is an opcode byte followed by optional parameters.
func parseStatus(b []byte) (Status, error) {
	if len(b) == 0 {
		return Status{}, errors.New("status: empty frame")
	}
	s := Status{Received: time.Now(), Op: StatusOp(b[0]), Raw: append([]byte(nil), b[1:]...)}
	switch s.Op {
	case StatusTargetSpeedChanged:
		if len(b) >= 3 {
			s.SpeedKmh = float64(binary.LittleEndian.Uint16(b[1:3])) / 100
		}
	case StatusTargetTimeChanged:
		if len(b) >= 3 {
			s.DurationSec = binary.LittleEndian.Uint16(b[1:3])
		}
	case StatusTargetDistanceChanged:
		if len(b) >= 4 {
			s.DistanceM = uint32(b[1]) | uint32(b[2])<<8 | uint32(b[3])<<16
		}
	}
	return s, nil
}

// parseTrainingStatus decodes a 0x2AD3 Training Status payload.
// Frame: flags(1) | training status(1) | optional UTF-8 string.
func parseTrainingStatus(b []byte) (TrainingStatus, error) {
	if len(b) < 2 {
		return TrainingStatus{}, errors.New("training status: short frame")
	}
	flags := b[0]
	ts := TrainingStatus{Received: time.Now(), Code: TrainingStatusCode(b[1])}
	if flags&0x01 != 0 && len(b) > 2 {
		ts.String = string(b[2:])
	}
	return ts, nil
}

// parseFeature decodes the 8-byte Treadmill Feature (0x2ACC) payload into
// a typed Feature struct. Bit assignments come from FTMS 1.0 §4.3.
func parseFeature(b []byte) (Feature, error) {
	if len(b) < 8 {
		return Feature{}, errors.New("feature: short frame")
	}
	fm := binary.LittleEndian.Uint32(b[0:4])
	ts := binary.LittleEndian.Uint32(b[4:8])

	bit := func(v uint32, n uint) bool { return v&(1<<n) != 0 }

	return Feature{
		AverageSpeedSupported:         bit(fm, 0),
		CadenceSupported:              bit(fm, 1),
		TotalDistanceSupported:        bit(fm, 2),
		InclinationSupported:          bit(fm, 3),
		ElevationGainSupported:        bit(fm, 4),
		PaceSupported:                 bit(fm, 5),
		StepCountSupported:            bit(fm, 6),
		ResistanceLevelSupported:      bit(fm, 7),
		StrideCountSupported:          bit(fm, 8),
		ExpendedEnergySupported:       bit(fm, 9),
		HeartRateMeasurementSupported: bit(fm, 10),
		MetabolicEquivalentSupported:  bit(fm, 11),
		ElapsedTimeSupported:          bit(fm, 12),
		RemainingTimeSupported:        bit(fm, 13),
		PowerMeasurementSupported:     bit(fm, 14),
		ForceOnBeltAndPowerOutputSupp: bit(fm, 15),
		UserDataRetentionSupported:    bit(fm, 16),

		SpeedTargetSettingSupported:         bit(ts, 0),
		InclinationTargetSettingSupported:   bit(ts, 1),
		ResistanceTargetSettingSupported:    bit(ts, 2),
		PowerTargetSettingSupported:         bit(ts, 3),
		HeartRateTargetSettingSupported:     bit(ts, 4),
		TargetedExpendedEnergySupported:     bit(ts, 5),
		TargetedStepNumberSupported:         bit(ts, 6),
		TargetedStrideNumberSupported:       bit(ts, 7),
		TargetedDistanceSupported:           bit(ts, 8),
		TargetedTrainingTimeSupported:       bit(ts, 9),
		TargetedTimeInTwoHrZonesSupported:   bit(ts, 10),
		TargetedTimeInThreeHrZonesSupported: bit(ts, 11),
		TargetedTimeInFiveHrZonesSupported:  bit(ts, 12),
		IndoorBikeSimulationSupported:       bit(ts, 13),
		WheelCircumferenceConfigSupp:        bit(ts, 14),
		SpinDownControlSupported:            bit(ts, 15),
		TargetedCadenceConfigSupported:      bit(ts, 16),
	}, nil
}

// parseSpeedRange decodes the 6-byte Supported Speed Range (0x2AD4) payload.
// Each value is sint16 in 1/100 km/h.
func parseSpeedRange(b []byte) (SpeedRange, error) {
	if len(b) < 6 {
		return SpeedRange{}, errors.New("speed range: short frame")
	}
	lo := int16(binary.LittleEndian.Uint16(b[0:2]))
	hi := int16(binary.LittleEndian.Uint16(b[2:4]))
	inc := uint16(binary.LittleEndian.Uint16(b[4:6]))
	return SpeedRange{
		Min:       float64(lo) / 100,
		Max:       float64(hi) / 100,
		Increment: float64(inc) / 100,
	}, nil
}
