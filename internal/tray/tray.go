package tray

import (
	"context"

	"fyne.io/systray"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// Start launches the system tray (blocks the caller, run in its own goroutine).
// getCtx is called lazily because the Wails context isn't available until
// OnStartup. onQuit is invoked when the user picks the "Exit" tray item.
func Start(iconBytes []byte, getCtx func() context.Context, onQuit func()) {
	systray.Run(func() {
		systray.SetIcon(iconBytes)
		systray.SetTitle("Weight Tracker")
		systray.SetTooltip("Weight Tracker")

		showItem := systray.AddMenuItem("Открыть", "Показать окно")
		systray.AddSeparator()
		quitItem := systray.AddMenuItem("Выход", "Закрыть приложение")

		go func() {
			for {
				select {
				case <-showItem.ClickedCh:
					if ctx := getCtx(); ctx != nil {
						wruntime.WindowShow(ctx)
						wruntime.WindowUnminimise(ctx)
					}
				case <-quitItem.ClickedCh:
					onQuit()
					return
				}
			}
		}()
	}, func() {})
}

// Stop tears down the tray goroutine.
func Stop() {
	systray.Quit()
}
