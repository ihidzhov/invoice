// Package config resolves where the application stores data and listens.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// Version is set at build time for releases.
var Version = "0.2.0"

const DefaultPort = 8740

type Config struct {
	DataDir      string
	Port         int
	PortExplicit bool // the user asked for this port, so do not pick another
	OpenBrowser  bool
	Demo         bool
}

func (c Config) DatabasePath() string { return filepath.Join(c.DataDir, "fastinvoice.db") }
func (c Config) BackupDir() string    { return filepath.Join(c.DataDir, "backups") }

// DefaultDataDir follows the convention of each operating system.
func DefaultDataDir() (string, error) {
	if dir := os.Getenv("FASTINVOICE_DATA_DIR"); dir != "" {
		return filepath.Abs(dir)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find your home folder: %w", err)
	}
	switch runtime.GOOS {
	case "windows":
		if dir := os.Getenv("LOCALAPPDATA"); dir != "" {
			return filepath.Join(dir, "FastInvoice"), nil
		}
		return filepath.Join(home, "AppData", "Local", "FastInvoice"), nil
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "FastInvoice"), nil
	}
	if dir := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(dir) {
		return filepath.Join(dir, "fastinvoice"), nil
	}
	return filepath.Join(home, ".local", "share", "fastinvoice"), nil
}

// Prepare creates the data folders and verifies that they are writable.
func (c Config) Prepare() error {
	if err := os.MkdirAll(c.BackupDir(), 0o700); err != nil {
		return fmt.Errorf("create the data folder %s: %w", c.DataDir, err)
	}
	probe, err := os.CreateTemp(c.DataDir, ".write-check-*")
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return fmt.Errorf("the data folder %s is not writable; choose another one with --data-dir", c.DataDir)
		}
		return fmt.Errorf("write to the data folder %s: %w", c.DataDir, err)
	}
	probe.Close()
	return os.Remove(probe.Name())
}
