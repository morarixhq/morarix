package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// resolveAbs resolves servicePath to an absolute path and confirms it's an
// existing directory.
func resolveAbs(servicePath string) (string, error) {
	absPath, err := filepath.Abs(servicePath)
	if err != nil {
		return "", fmt.Errorf("resolving service path: %w", err)
	}
	info, err := os.Stat(absPath)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("service path does not exist or is not a directory: %s", absPath)
	}
	return absPath, nil
}
