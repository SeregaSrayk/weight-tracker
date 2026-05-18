// Package treadmill is a BLE client for treadmills speaking the standard
// Bluetooth FTMS profile (Fitness Machine Service, 0x1826).
//
// It is independent of Wails and the rest of the app — exposes a small
// synchronous API plus typed event callbacks. Higher layers (the Wails
// *app.App, the React UI) wire it into the application: bind commands to
// buttons, persist incoming sessions into treadmill_sessions, etc.
//
// The pure-Go BLE stack is tinygo.org/x/bluetooth. On Windows it goes
// through WinRT (no CGO), which keeps the project's self-contained-exe
// guarantee intact.
//
// Spec references:
//   - Fitness Machine Service 1.0
//     https://www.bluetooth.com/specifications/specs/fitness-machine-service-1-0/
//   - GATT Specification Supplement (characteristic field encodings)
package treadmill
