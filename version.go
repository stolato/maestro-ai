package main

import (
	_ "embed"
	"encoding/json"
)

//go:embed wails.json
var wailsConfig []byte

// Version comes from wails.json, which also gives the bundle its version.
func (a *App) Version() string {
	var c struct {
		Info struct {
			ProductVersion string `json:"productVersion"`
		} `json:"info"`
	}
	json.Unmarshal(wailsConfig, &c)
	return c.Info.ProductVersion
}
