package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/coopenomics/kandev-plugin-releases/internal"
	"github.com/kdlbs/kandev/pluginsdk"
)

func main() {
	dataDir := os.Getenv("KANDEV_PLUGIN_DATA_DIR")
	if dataDir == "" {
		home, _ := os.UserHomeDir()
		dataDir = filepath.Join(home, ".kandev", "plugins-data", "kandev-plugin-releases")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		log.Fatalf("kandev-plugin-releases: create data dir: %v", err)
	}

	p, err := internal.NewReleasesPlugin(dataDir)
	if err != nil {
		log.Fatalf("kandev-plugin-releases: init failed: %v", err)
	}
	defer p.Close()

	pluginsdk.Serve(p)
}
