// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dirs

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/adrg/xdg"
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
}

const (
	// appName names gofi's subdirectory in each base directory.
	appName = "gofi"
	// privateMode keeps gofi's directories readable by the owner only.
	privateMode = 0o700
	// socketIDBytes is how many bytes of the data directory hash name its socket.
	socketIDBytes = 8
)

// ErrNoBaseDir is returned when the OS reports no base directory for gofi's files.
var ErrNoBaseDir = errors.New("no base directory")

// Resolve returns gofi's directories. dataOverride, when not empty, replaces the data directory.
// The directories are not created. Call [Dirs.Ensure] for that.
func Resolve(dataOverride string) (Dirs, error) {
	if slices.Contains([]string{xdg.DataHome, xdg.ConfigHome, xdg.CacheHome, xdg.StateHome, xdg.RuntimeDir}, "") {
		return Dirs{}, ErrNoBaseDir
	}

	resolved := Dirs{
		Data:    filepath.Join(xdg.DataHome, appName),
		Config:  filepath.Join(xdg.ConfigHome, appName),
		Cache:   filepath.Join(xdg.CacheHome, appName),
		State:   filepath.Join(xdg.StateHome, appName),
		Runtime: filepath.Join(xdg.RuntimeDir, appName),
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

// Art returns the directory of the cover art cache, inside the cache directory, because every
// file in it can be fetched again.
//
// Returns:
//   - string: the art directory, such as $XDG_CACHE_HOME/gofi/art.
func (d *Dirs) Art() string {
	return filepath.Join(d.Cache, "art")
}

// Database returns the database file path.
func (d *Dirs) Database() string {
	return filepath.Join(d.Data, "gofi.db")
}

// Ensure creates any missing directories with owner-only permissions. Existing directories keep
// their permissions, since the data directory may be one the user set up and chose with
// --data-dir. The database and the secrets file in it are readable by the owner only on their
// own.
func (d *Dirs) Ensure() error {
	for _, dir := range []string{d.Data, d.Config, d.Cache, d.State, d.Runtime} {
		err := os.MkdirAll(dir, privateMode)
		if err != nil {
			return fmt.Errorf("create directory: %w", err)
		}
	}

	return nil
}

// Lock returns the single-instance lock file path. It sits next to the database it protects.
func (d *Dirs) Lock() string {
	return filepath.Join(d.Data, "gofi.lock")
}

// RadioSearch returns the file that keeps the station IDs of the last radio-browser.info search,
// so a short ID from it names a station. It sits inside the cache directory, because a search
// can run again.
//
// Returns:
//   - string: the file, such as $XDG_CACHE_HOME/gofi/radio-search.json.
func (d *Dirs) RadioSearch() string {
	return filepath.Join(d.Cache, "radio-search.json")
}

// SecretsFile returns the path of the encrypted secrets file, used when the user chose it over
// the OS keyring.
func (d *Dirs) SecretsFile() string {
	return filepath.Join(d.Data, "secrets.age")
}

// Socket returns the control socket path of the data directory. Each data directory gets its
// own socket, named after a hash of its path, so instances with different data directories do
// not collide and the path stays short enough to bind.
func (d *Dirs) Socket() string {
	sum := sha256.Sum256([]byte(d.Data))

	return filepath.Join(d.Runtime, hex.EncodeToString(sum[:socketIDBytes])+".sock")
}

// Themes returns the directory of the themes the user imported, which the theme picker lists
// after the built-in ones.
func (d *Dirs) Themes() string {
	return filepath.Join(d.Config, "themes")
}

// Music returns the user's music folder as the OS reports it, or "" when there is none.
func Music() string {
	return xdg.UserDirs.Music
}
