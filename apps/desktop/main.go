package main

import (
	"embed"
	"log"
	"net/url"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// frontend/dist is the apps/web production build, copied in by
// `task desktop:build` (scripts/copy-web-dist.ts desktop). Only .gitkeep is
// checked in; `wails3 dev` serves apps/web from its Vite dev server instead.
//
//go:embed all:frontend/dist
var assets embed.FS

// defaultServerURL is where the Open POS server listens in local development.
const defaultServerURL = "http://localhost:8080"

func main() {
	serverURL := os.Getenv("OPENPOS_SERVER_URL")
	if serverURL == "" {
		serverURL = defaultServerURL
	}
	target, err := url.Parse(serverURL)
	if err != nil || target.Scheme == "" || target.Host == "" {
		log.Fatalf("OPENPOS_SERVER_URL %q is not an absolute URL", serverURL)
	}

	app := application.New(application.Options{
		Name:        "Open POS",
		Description: "Open POS desktop app",
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: application.ChainMiddleware(serverProxy(target), spaFallback()),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "Open POS",
		Width:  1280,
		Height: 800,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		URL: "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
