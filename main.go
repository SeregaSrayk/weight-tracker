package main

import (
	"context"
	"embed"
	"net/http"
	"os"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"weight-tracker/internal/app"
	"weight-tracker/internal/photos"
	"weight-tracker/internal/tray"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/windows/icon.ico
var trayIcon []byte

// App is a thin wrapper around *app.App. Its sole job is to keep the type
// inside `package main` so Wails registers the binding namespace as `main`
// (the frontend's generated wailsjs/go/main/App.* relies on that name).
// All real logic lives in internal/app; methods are promoted via embedding.
type App struct {
	*app.App
}

func main() {
	startMinimized := false
	for _, a := range os.Args[1:] {
		switch strings.ToLower(strings.TrimLeft(a, "-/")) {
		case "minimized", "minimize", "tray":
			startMinimized = true
		}
	}

	a := &App{App: app.New(startMinimized)}

	go tray.Start(
		trayIcon,
		func() context.Context { return a.Context() },
		func() { a.RequestQuit() },
	)

	err := wails.Run(&options.App{
		Title:     "Weight Tracker",
		Width:     1200,
		Height:    820,
		MinWidth:  900,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets:  assets,
			Handler: http.HandlerFunc(photos.Handler),
		},
		BackgroundColour: &options.RGBA{R: 11, G: 14, B: 23, A: 1},
		StartHidden:      startMinimized,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "weight-tracker-7f3a4d2e-1f7b-4c9a-9b87-e8d3a5c2b1a0",
			OnSecondInstanceLaunch: a.OnSecondInstance,
		},
		OnStartup:     a.Startup,
		OnDomReady:    a.OnDomReady,
		OnBeforeClose: a.OnBeforeClose,
		OnShutdown:    a.Shutdown,
		Bind:          []interface{}{a},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}

	tray.Stop()
}
