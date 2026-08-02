package main

import (
	"fmt"
	"log"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

// currentVersion is overridden at release build time via
// -ldflags "-X main.currentVersion=X.Y.Z" (see build/*/Taskfile.yml). Dev
// builds report "dev", which the GitHub provider always treats as
// out-of-date, so "Check for Updates" is exercisable locally too.
var currentVersion = "dev"

// updateRepo is the GitHub repository (owner/name) that release tags and
// update assets are published to. See .github/workflows/release.yml.
const updateRepo = "mgueregath/navoro"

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

	appName := "navoro"
	if currentVersion == "dev" {
		appName = "navoro (dev)"
	}

	a := application.New(application.Options{
		Name:        appName,
		Description: "Standalone database explorer",
		Mac: application.MacOptions{
			ActivationPolicy: application.ActivationPolicyRegular,
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	gh, err := github.New(github.Config{
		Repository:    updateRepo,
		ChecksumAsset: "SHA256SUMS",
	})
	if err != nil {
		log.Fatalf("github.New: %v", err)
	}
	if err := a.Updater.Init(updater.Config{
		CurrentVersion: currentVersion,
		Providers:      []updater.Provider{gh},
	}); err != nil {
		log.Fatalf("Updater.Init: %v", err)
	}
	app.appVersion = currentVersion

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
		Title:            appName,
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
