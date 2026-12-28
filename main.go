package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"log"
	"os"

	"github.com/stolato/maestro-ai/internal/app"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed wails.json
var wailsConfig []byte

// version comes from wails.json, which also gives the bundle its version.
func version() string {
	var c struct {
		Info struct {
			ProductVersion string `json:"productVersion"`
		} `json:"info"`
	}
	json.Unmarshal(wailsConfig, &c)
	return c.Info.ProductVersion
}

func main() {
	// The updater asks a downloaded program for its version, which also proves that it runs on this system.
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(version())
		return
	}
	if err := app.Run(assets, version()); err != nil {
		log.Fatal(err)
	}
}
