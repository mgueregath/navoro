package main

import (
	"fmt"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func main() {
	app := NewApp()

	mux, err := app.buildMux()
	if err != nil {
		panic(fmt.Errorf("navoro: %w", err))
	}
	port, err := servePort(mux)
	if err != nil {
		panic(fmt.Errorf("navoro: %w", err))
	}

	a := application.New(application.Options{
		Name:        "navoro",
		Description: "Standalone database explorer",
		Mac: application.MacOptions{
			ActivationPolicy: application.ActivationPolicyRegular,
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	// FRONTEND_DEVSERVER_URL is the exact env var Wails itself reads
	// (internal/assetserver.GetDevServerURL) and sets when the app is
	// launched via `wails3 dev`/`task dev` — pointing the window there gives
	// real Vite hot reload. Its dev proxy (core/frontend/vite.config.js)
	// forwards /vault-api, /connections-api and /db-api to our own mux
	// above, which always runs regardless of dev/production. Outside a
	// `wails3 dev` session (plain `go run .`, or a packaged build) this is
	// unset and the window loads straight from our own server.
	windowURL := fmt.Sprintf("http://127.0.0.1:%d/", port)
	if devURL := os.Getenv("FRONTEND_DEVSERVER_URL"); devURL != "" {
		windowURL = devURL
	}

	win := a.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "navoro",
		URL:              windowURL,
		Width:            1400,
		Height:           900,
		MinWidth:         1000,
		MinHeight:        700,
		StartState:       application.WindowStateMaximised,
		BackgroundColour: application.NewRGB(17, 24, 39),
		Mac: application.MacWindow{
			TitleBar: application.MacTitleBar{
				AppearsTransparent: true,
				Hide:               false,
				HideTitle:          true,
				FullSizeContent:    true,
			},
			Backdrop: application.MacBackdropNormal,
		},
	})
	win.Show()
	win.Focus()

	if err := a.Run(); err != nil {
		println("navoro error:", err.Error())
	}
}
