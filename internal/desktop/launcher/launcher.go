// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package launcher

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/nicholas-fedor/gofi/internal/desktop/mpris"
	"github.com/nicholas-fedor/gofi/internal/desktop/systemd"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// Starter runs a command as a transient user unit.
type Starter interface {
	// StartTransient runs argv as the transient unit name.
	StartTransient(ctx context.Context, name, description string, argv []string) error
}

// SettingReader reads the terminal setting.
type SettingReader interface {
	// Get returns a setting's value.
	Get(ctx context.Context, key string) (settings.Value, error)
}

// Launcher opens the TUI of gofi serve in a terminal, and stops gofi serve, for the desktop's
// controls of it, such as the media controls.
type Launcher struct {
	// stop stops gofi serve.
	stop func()
	// cfg holds desktop.terminal.
	cfg SettingReader
	// units runs the terminal.
	units Starter
	// gofi is the gofi binary the terminal runs.
	gofi string
	// path is the search path for a terminal named without a folder, as PATH holds it.
	path string
	// opened counts the terminals opened, which names their units.
	opened atomic.Uint64
}

// The terminal setting and the units of the terminals.
const (
	// terminalKey is the terminal the TUI opens in, such as konsole -e.
	terminalKey = "desktop.terminal"
	// description is what a terminal's unit runs, as systemctl shows it.
	description = "gofi in a terminal"
	// executableBits are the mode bits of a file anyone may run.
	executableBits = 0o111
)

var (
	// ErrNoTerminal is returned when desktop.terminal names no terminal.
	ErrNoTerminal = errors.New("desktop.terminal names no terminal")
	// ErrNotFound is returned when the terminal cannot be found.
	ErrNotFound = errors.New("terminal not found")
)

// The user's systemd manager runs the terminals, gofi's settings name them, and the media
// controls raise and quit gofi serve through the launcher.
var (
	_ Starter       = systemd.User{}
	_ SettingReader = (*settings.Settings)(nil)
	_ mpris.App     = (*Launcher)(nil)
)

// New returns a launcher.
//
// Parameters:
//   - cfg: the settings, with desktop.terminal.
//   - units: runs the terminal as a user unit, such as [systemd.User].
//   - gofi: the gofi binary the terminal runs, such as [os.Executable] gives it.
//   - path: where a terminal named without a folder is looked for, as PATH holds it.
//   - stop: stops gofi serve.
//
// Returns:
//   - *Launcher: the launcher.
func New(cfg SettingReader, units Starter, gofi, path string, stop func()) *Launcher {
	return &Launcher{stop: stop, cfg: cfg, units: units, gofi: gofi, path: path, opened: atomic.Uint64{}}
}

// Self returns the gofi binary that runs, for the terminal to run, or gofi, to look it up on
// the terminal's search path, when the binary cannot be found.
//
// Returns:
//   - string: the binary.
func Self() string {
	self, err := os.Executable()
	if err != nil {
		return "gofi"
	}

	return self
}

// OpenTUI opens the terminal desktop.terminal names, running gofi, which opens the TUI of gofi
// serve. The setting splits into words at spaces, the terminal first, and gofi comes after the
// last.
//
// Parameters:
//   - ctx: bounds the read and the start.
//
// Returns:
//   - error: [ErrNoTerminal], [ErrNotFound], or the read or start failure.
func (l *Launcher) OpenTUI(ctx context.Context) error {
	value, err := l.cfg.Get(ctx, terminalKey)
	if err != nil {
		return fmt.Errorf("read %s: %w", terminalKey, err)
	}

	words := strings.Fields(value.Text)
	if len(words) == 0 {
		return ErrNoTerminal
	}

	program, err := find(words[0], l.path)
	if err != nil {
		return err
	}

	argv := append(append([]string{program}, words[1:]...), l.gofi)
	name := "app-gofi-" + strconv.Itoa(os.Getpid()) + "-" + strconv.FormatUint(l.opened.Add(1), 10) + ".service"

	err = l.units.StartTransient(ctx, name, description, argv)
	if err != nil {
		return fmt.Errorf("open %s: %w", words[0], err)
	}

	return nil
}

// Quit stops gofi serve.
func (l *Launcher) Quit() {
	l.stop()
}

// Raise opens the TUI of gofi serve, as OpenTUI does.
//
// Parameters:
//   - ctx: bounds the read and the start.
//
// Returns:
//   - error: the failure OpenTUI returns.
func (l *Launcher) Raise(ctx context.Context) error {
	return l.OpenTUI(ctx)
}

// find returns the absolute path of a program: the name itself when it has a folder, or the
// first runnable file of that name in path.
//
// Parameters:
//   - name: the program, such as konsole or /usr/bin/konsole.
//   - path: the search path, as PATH holds it.
//
// Returns:
//   - string: the program's absolute path.
//   - error: [ErrNotFound] when no runnable file has the name.
func find(name, path string) (string, error) {
	if strings.ContainsRune(name, filepath.Separator) {
		abs, err := filepath.Abs(name)
		if err == nil && runnable(abs) {
			return abs, nil
		}

		return "", fmt.Errorf("%w: %s", ErrNotFound, name)
	}

	for _, dir := range filepath.SplitList(path) {
		if !filepath.IsAbs(dir) {
			continue
		}

		candidate := filepath.Join(dir, name)
		if runnable(candidate) {
			return candidate, nil
		}
	}

	return "", fmt.Errorf("%w: %s", ErrNotFound, name)
}

// runnable reports whether path is a regular file anyone may run.
//
// Parameters:
//   - path: the file.
//
// Returns:
//   - bool: whether it is runnable.
func runnable(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&fs.FileMode(executableBits) != 0
}
