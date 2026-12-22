// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dirs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/adrg/xdg"

	"github.com/nicholas-fedor/gofi/internal/build"
)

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
	// Runtime holds the control socket.
	Runtime string
	// Temp holds the control socket instead when its path in Runtime is too long to bind. It is a
	// directory of the user's own in the system's temporary directory, such as /tmp/gofi-1000. It
	// is "" on systems where the socket always stays in Runtime.
	Temp string
}

const (
	// appName names gofi's subdirectory in each base directory.
	appName = build.Name
	// privateMode makes gofi's directories readable by the owner only.
	privateMode = 0o700
)

// errNoBaseDir is returned when the OS reports no base directory for gofi's files.
var errNoBaseDir = errors.New("no base directory")

// Resolve returns gofi's directories without creating them, which [Dirs.Ensure] does. A
// dataOverride that is not empty replaces the data directory.
//
// Parameters:
//   - dataOverride: the data directory to use, or empty for the default.
//
// Returns:
//   - Dirs: the directories.
//   - error: that the environment has no base directory, or the failure to make dataOverride
//     absolute.
func Resolve(dataOverride string) (Dirs, error) {
	if slices.Contains([]string{xdg.DataHome, xdg.ConfigHome, xdg.CacheHome, xdg.StateHome, xdg.RuntimeDir}, "") {
		return Dirs{}, errNoBaseDir
	}

	resolved := Dirs{
		Data:    filepath.Join(xdg.DataHome, appName),
		Config:  filepath.Join(xdg.ConfigHome, appName),
		Cache:   filepath.Join(xdg.CacheHome, appName),
		State:   filepath.Join(xdg.StateHome, appName),
		Runtime: filepath.Join(xdg.RuntimeDir, appName),
		Temp:    tempDir(),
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

// Art returns the directory of the cover art cache. It is inside the cache directory, because every
// file in it can be fetched again.
//
// Returns:
//   - string: the art directory, such as $XDG_CACHE_HOME/gofi/art.
func (d *Dirs) Art() string {
	return filepath.Join(d.Cache, "art")
}

// Database returns the database file path.
//
// Returns:
//   - string: the path.
func (d *Dirs) Database() string {
	return filepath.Join(d.Data, "gofi.db")
}

// Ensure creates any missing directories with owner-only permissions.
//
// Existing directories keep their permissions, since the data directory may be one the user set up
// and chose with --data-dir. The database and the secrets file in it are readable by the owner only
// on their own. When the socket is in Temp, Ensure also creates that directory and checks that it
// is a private directory of this user's own.
//
// Returns:
//   - error: a refusal of a socket directory that is not private, or the failure to create a
//     directory.
func (d *Dirs) Ensure() error {
	for _, dir := range []string{d.Data, d.Config, d.Cache, d.State, d.Runtime} {
		err := os.MkdirAll(dir, privateMode)
		if err != nil {
			return fmt.Errorf("create directory: %w", err)
		}
	}

	return d.ensureSocketDir()
}

// Lock returns the path of the single-instance lock file. The file is next to the database it
// protects.
//
// Returns:
//   - string: the path.
func (d *Dirs) Lock() string {
	return filepath.Join(d.Data, "gofi.lock")
}

// Log returns the log file, inside the state directory.
//
// Returns:
//   - string: the log file, such as $XDG_STATE_HOME/gofi/gofi.log.
func (d *Dirs) Log() string {
	return filepath.Join(d.State, "gofi.log")
}

// RadioSearch returns the file that keeps the station IDs of the last radio-browser.info search. A
// short ID from that search identifies a station through it. The file is inside the cache
// directory, because a search can run again.
//
// Returns:
//   - string: the file, such as $XDG_CACHE_HOME/gofi/radio-search.json.
func (d *Dirs) RadioSearch() string {
	return filepath.Join(d.Cache, "radio-search.json")
}

// SecretsFile returns the path of the encrypted secrets file, used when the user chose it over the
// OS keyring.
//
// Returns:
//   - string: the path.
func (d *Dirs) SecretsFile() string {
	return filepath.Join(d.Data, "secrets.age")
}

// Themes returns the directory of the themes the user imported, which the theme picker lists after
// the built-in ones.
//
// Returns:
//   - string: the directory.
func (d *Dirs) Themes() string {
	return filepath.Join(d.Config, "themes")
}

// Music returns the user's music folder as the OS reports it, or "" when there is none.
//
// Returns:
//   - string: the folder, or empty.
func Music() string {
	return xdg.UserDirs.Music
}
