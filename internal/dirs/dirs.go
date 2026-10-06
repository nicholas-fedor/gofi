// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package dirs resolves where gofi keeps its files, following the XDG base directory layout on
// every OS (with the OS conventions adrg/xdg applies on macOS and Windows).
package dirs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/adrg/xdg"
)

const (
	// appName names gofi's subdirectory in each base directory.
	appName = "gofi"
	// privateMode keeps gofi's directories readable by the owner only.
	privateMode = 0o700
)

// ErrNoBaseDir is returned when the OS reports no base directory for gofi's files.
var ErrNoBaseDir = errors.New("no base directory")

// Dirs are gofi's directories.
type Dirs struct {
	// Data holds the database and the opt-in secrets file.
	Data string
	// Config holds exported settings and imported themes.
	Config string
	// Cache holds artwork and other files that can be rebuilt.
	Cache string
	// State holds logs.
	State string
}

// Resolve returns gofi's directories. dataOverride, when not empty, replaces the data directory.
// The directories are not created. Call [Dirs.Ensure] for that.
func Resolve(dataOverride string) (Dirs, error) {
	if xdg.DataHome == "" || xdg.ConfigHome == "" || xdg.CacheHome == "" || xdg.StateHome == "" {
		return Dirs{}, ErrNoBaseDir
	}

	resolved := Dirs{
		Data:   filepath.Join(xdg.DataHome, appName),
		Config: filepath.Join(xdg.ConfigHome, appName),
		Cache:  filepath.Join(xdg.CacheHome, appName),
		State:  filepath.Join(xdg.StateHome, appName),
	}

	if dataOverride != "" {
		abs, err := filepath.Abs(dataOverride)
		if err != nil {
			return Dirs{}, fmt.Errorf("resolve data directory: %w", err)
		}

		resolved.Data = abs
	}

	return resolved, nil
}

// Ensure creates any missing directories with owner-only permissions. Existing directories keep
// their permissions.
func (d *Dirs) Ensure() error {
	for _, dir := range []string{d.Data, d.Config, d.Cache, d.State} {
		err := os.MkdirAll(dir, privateMode)
		if err != nil {
			return fmt.Errorf("create directory: %w", err)
		}
	}

	return nil
}

// Database returns the database file path.
func (d *Dirs) Database() string {
	return filepath.Join(d.Data, "gofi.db")
}

// Lock returns the single-instance lock file path. It sits next to the database it protects.
func (d *Dirs) Lock() string {
	return filepath.Join(d.Data, "gofi.lock")
}

// Music returns the user's music folder as the OS reports it, or "" when there is none.
func Music() string {
	return xdg.UserDirs.Music
}
