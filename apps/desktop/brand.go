package main

import (
	_ "embed"
	"encoding/json"
)

//go:embed brand_config.json
var embeddedBrandJSON []byte

type desktopBrand struct {
	AppName     string `json:"appName"`
	Description string `json:"description"`
	WindowTitle string `json:"windowTitle"`
}

func loadDesktopBrand() desktopBrand {
	b := desktopBrand{
		AppName:     "Open POS",
		Description: "Open POS desktop app",
		WindowTitle: "Open POS",
	}
	_ = json.Unmarshal(embeddedBrandJSON, &b)
	return b
}
