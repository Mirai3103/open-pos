package brand

import (
	_ "embed"
	"encoding/json"
)

//go:embed brand_config.json
var embeddedBrandJSON []byte

// Config holds build-time launcher brand names synchronized from root brand.json.
type Config struct {
	AppName      string `json:"appName"`
	LauncherName string `json:"launcherName"`
	WindowTitle  string `json:"windowTitle"`
}

var current = load()

func load() Config {
	c := Config{
		AppName:      "Open POS",
		LauncherName: "Open POS Launcher",
		WindowTitle:  "Open POS Launcher",
	}
	_ = json.Unmarshal(embeddedBrandJSON, &c)
	return c
}

// Current returns the build-time launcher brand configuration.
func Current() Config {
	return current
}
