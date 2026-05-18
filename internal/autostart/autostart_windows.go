package autostart

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows/registry"
)

const (
	runRegPath    = `Software\Microsoft\Windows\CurrentVersion\Run`
	autostartName = "WeightTracker"
)

// Enabled reports whether the app is registered to launch with Windows.
func Enabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runRegPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(autostartName)
	return err == nil
}

// Set toggles the Windows autostart registry entry for the current executable.
func Set(enabled bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runRegPath, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if enabled {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		return k.SetStringValue(autostartName, fmt.Sprintf(`"%s" --minimized`, exe))
	}
	if err := k.DeleteValue(autostartName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
