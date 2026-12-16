package main

import (
	"embed"
	"log"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// frontend/dist is the apps/web production build, copied in by
// `task desktop:build` (scripts/copy-web-dist.ts desktop). Only .gitkeep is
// checked in; `wails3 dev` serves apps/web from its Vite dev server instead.
//
//go:embed all:frontend/dist
var assets embed.FS

// appVersion is injected at build time via -ldflags="-X main.appVersion=<version>".
var appVersion = "dev"

func main() {
	cfgPath, err := DefaultConfigPath()
	if err != nil {
		log.Fatalf("resolve desktop config path: %v", err)
	}

	store := NewConfigStore(cfgPath, os.Getenv("OPENPOS_SERVER_URL"))
	state, err := store.Load()
	if err != nil {
		log.Fatalf("load desktop config: %v", err)
	}

	var initialTarget *url.URL
	if state.ServerURL != "" {
		parsed, _, parseErr := NormalizeServerURL(state.ServerURL)
		if parseErr != nil {
			log.Fatalf("invalid server URL %q: %v", state.ServerURL, parseErr)
		}
		initialTarget = parsed
	}

	proxy := NewDynamicProxy(initialTarget)
	probeClient := &http.Client{Timeout: 5 * time.Second}

	brand := loadDesktopBrand()

	app := application.New(application.Options{
		Name:        brand.AppName,
		Description: brand.Description,
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
			Middleware: application.ChainMiddleware(
				desktopConfigMiddleware(store, proxy, appVersion, probeClient),
				proxy.Middleware(),
				spaFallback(),
			),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  brand.WindowTitle,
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
