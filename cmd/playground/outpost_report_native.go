//go:build !js

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// storeReport writes the report to GOJE_REPORT_DIR, or to the game's settings
// directory when that is not set, and returns the path of the file.
func storeReport(slot int, data []byte) (string, error) {
	dir := os.Getenv("GOJE_REPORT_DIR")
	if dir == "" {
		config, err := os.UserConfigDir()
		if err != nil {
			return "", fmt.Errorf("find the settings directory: %w", err)
		}
		dir = filepath.Join(config, "goje", outpostGame)
	}
	// #nosec G703 -- the directory is the player's own choice.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create the report directory: %w", err)
	}
	path := filepath.Join(dir, "outpost-desync-"+strconv.Itoa(slot)+".json")
	// #nosec G703 -- the directory is the player's own choice.
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", fmt.Errorf("write the report: %w", err)
	}
	return path, nil
}
