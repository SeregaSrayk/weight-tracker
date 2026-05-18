package treadmill

import "time"

// ConnState is the high-level lifecycle of the treadmill client.
type ConnState int

const (
	StateDisconnected ConnState = iota
	StateScanning
	StateConnecting
	StateConnected   // characteristics discovered, notifications wired
	StateControlled  // RequestControl succeeded, control commands accepted
)

func (s ConnState) String() string {
	switch s {
	case StateDisconnected:
		return "disconnected"
	case StateScanning:
		return "scanning"
	case StateConnecting:
		return "connecting"
	case StateConnected:
		return "connected"
	case StateControlled:
		return "controlled"
	default:
		return "unknown"
	}
}

// Device is one BLE peripheral discovered during Scan.
type Device struct {
	Address string // platform-stable string; on Windows this is the BT MAC
	Name    string // advertised local name (may be empty)
	RSSI    int    // signal strength in dBm (closer to 0 = stronger)
}

// Data is one decoded Treadmill Data (0x2ACD) notification.
//
// Only fields whose flag was set in the frame are populated; the matching
// Has* boolean tells you whether the value is valid. Speed is km/h, distance
// is meters, energy is kcal, time is seconds, heart rate is bpm.
type Data struct {
	Received time.Time

	InstantSpeed   float64
	HasInstantSpeed bool

	AverageSpeed    float64
	HasAverageSpeed bool

	TotalDistance    uint32 // meters
	HasTotalDistance bool

	Inclination    float64 // percent
	RampAngle      float64 // degrees
	HasInclination bool

	PositiveElevationGain float64 // meters
	NegativeElevationGain float64 // meters
	HasElevationGain      bool

	InstantPace    float64 // seconds per km
	HasInstantPace bool

	AveragePace    float64
	HasAveragePace bool

	TotalEnergy        uint16 // kcal
	EnergyPerHour      uint16 // kcal/h
	EnergyPerMinute    uint8  // kcal/min
	HasExpendedEnergy  bool

	HeartRate    uint8
	HasHeartRate bool

	MetabolicEquivalent    float64
	HasMetabolicEquivalent bool

	ElapsedTime    uint16 // seconds
	HasElapsedTime bool

	RemainingTime    uint16 // seconds
	HasRemainingTime bool
}

// Status decodes a Fitness Machine Status (0x2ADA) notification.
// Op gives the kind of event; numeric parameters live in *Params* fields
// depending on Op.
type Status struct {
	Received time.Time
	Op       StatusOp
	// SpeedKmh is set when Op == StatusTargetSpeedChanged or similar.
	SpeedKmh float64
	// DurationSec is set when Op refers to a time parameter.
	DurationSec uint16
	// DistanceM is set when Op refers to a distance parameter.
	DistanceM uint32
	// Raw payload after the opcode (for ops we don't fully decode).
	Raw []byte
}

// StatusOp lists the Fitness Machine Status opcodes we care about. The full
// list is in FTMS 1.0 §4.17; we keep the common subset.
type StatusOp uint8

const (
	StatusReset                   StatusOp = 0x01
	StatusStoppedByUser           StatusOp = 0x02 // parameter: 0x01=stop, 0x02=pause
	StatusStoppedBySafetyKey      StatusOp = 0x03
	StatusStartedOrResumedByUser  StatusOp = 0x04
	StatusTargetSpeedChanged      StatusOp = 0x05
	StatusTargetInclineChanged    StatusOp = 0x06
	StatusTargetDistanceChanged   StatusOp = 0x09
	StatusTargetTimeChanged       StatusOp = 0x0A
	StatusControlPermissionLost   StatusOp = 0xFF // synthetic; spec uses CP responses
)

// TrainingStatus is one decoded Training Status (0x2AD3) value.
type TrainingStatus struct {
	Received time.Time
	Code     TrainingStatusCode
	// String is the optional human-readable status string from the frame,
	// if the dorozhka chose to include one. Often empty.
	String string
}

// TrainingStatusCode values from FTMS 1.0 §4.10.
type TrainingStatusCode uint8

const (
	TrainingOther                TrainingStatusCode = 0x00
	TrainingIdle                 TrainingStatusCode = 0x01
	TrainingWarmingUp            TrainingStatusCode = 0x02
	TrainingLowIntensity         TrainingStatusCode = 0x03
	TrainingHighIntensity        TrainingStatusCode = 0x04
	TrainingRecovery             TrainingStatusCode = 0x05
	TrainingInterval             TrainingStatusCode = 0x06
	TrainingCardiovascular       TrainingStatusCode = 0x07
	TrainingLowCalorieBurn       TrainingStatusCode = 0x08
	TrainingHighCalorieBurn      TrainingStatusCode = 0x09
	TrainingFatBurn              TrainingStatusCode = 0x0A
	TrainingAerobic              TrainingStatusCode = 0x0B
	TrainingAnaerobic            TrainingStatusCode = 0x0C
	TrainingSpeedOutsideRange    TrainingStatusCode = 0x0D
	TrainingCoolDown             TrainingStatusCode = 0x0E
	TrainingWatt                 TrainingStatusCode = 0x0F
	TrainingManual               TrainingStatusCode = 0x10
	TrainingPreWorkout           TrainingStatusCode = 0x11
	TrainingPostWorkout          TrainingStatusCode = 0x12
)

// Feature describes what the connected treadmill supports. Decoded from the
// 8-byte Treadmill Feature (0x2ACC) — first 4 bytes are "Fitness Machine
// Features", next 4 are "Target Setting Features".
type Feature struct {
	// Fitness Machine Features
	AverageSpeedSupported          bool
	CadenceSupported               bool
	TotalDistanceSupported         bool
	InclinationSupported           bool
	ElevationGainSupported         bool
	PaceSupported                  bool
	StepCountSupported             bool
	ResistanceLevelSupported       bool
	StrideCountSupported           bool
	ExpendedEnergySupported        bool
	HeartRateMeasurementSupported  bool
	MetabolicEquivalentSupported   bool
	ElapsedTimeSupported           bool
	RemainingTimeSupported         bool
	PowerMeasurementSupported      bool
	ForceOnBeltAndPowerOutputSupp  bool
	UserDataRetentionSupported     bool

	// Target Setting Features
	SpeedTargetSettingSupported          bool
	InclinationTargetSettingSupported    bool
	ResistanceTargetSettingSupported     bool
	PowerTargetSettingSupported          bool
	HeartRateTargetSettingSupported      bool
	TargetedExpendedEnergySupported      bool
	TargetedStepNumberSupported          bool
	TargetedStrideNumberSupported        bool
	TargetedDistanceSupported            bool
	TargetedTrainingTimeSupported        bool
	TargetedTimeInTwoHrZonesSupported    bool
	TargetedTimeInThreeHrZonesSupported  bool
	TargetedTimeInFiveHrZonesSupported   bool
	IndoorBikeSimulationSupported        bool
	WheelCircumferenceConfigSupp         bool
	SpinDownControlSupported             bool
	TargetedCadenceConfigSupported       bool
}

// SpeedRange is the supported speed range (0x2AD4): minimum, maximum,
// minimum increment — all in km/h.
type SpeedRange struct {
	Min       float64
	Max       float64
	Increment float64
}

// ControlResult is the result code returned by the treadmill on the
// Control Point indication.
type ControlResult uint8

const (
	ResultSuccess                ControlResult = 0x01
	ResultOpCodeNotSupported     ControlResult = 0x02
	ResultInvalidParameter       ControlResult = 0x03
	ResultOperationFailed        ControlResult = 0x04
	ResultControlNotPermitted    ControlResult = 0x05
)

func (r ControlResult) OK() bool { return r == ResultSuccess }

func (r ControlResult) String() string {
	switch r {
	case ResultSuccess:
		return "success"
	case ResultOpCodeNotSupported:
		return "op code not supported"
	case ResultInvalidParameter:
		return "invalid parameter"
	case ResultOperationFailed:
		return "operation failed"
	case ResultControlNotPermitted:
		return "control not permitted"
	default:
		return "unknown"
	}
}
