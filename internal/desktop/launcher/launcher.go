// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package launcher

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/nicholas-fedor/gofi/internal/desktop/mpris"
	"github.com/nicholas-fedor/gofi/internal/desktop/systemd"
	"github.com/nicholas-fedor/gofi/internal/desktop/terminal"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// Starter runs a command as a transient user unit.
type Starter interface {
	// StartTransient runs argv as the transient unit name.
	StartTransient(ctx context.Context, name, description string, argv []string) error
}

// Terminals finds the terminals, as the Default Terminal Execution Specification has it.
type Terminals interface {
	// Default returns the terminal the user prefers.
	Default() (terminal.Entry, error)
	// Find returns the installed terminal of an entry ID.
	Find(id string) (terminal.Entry, error)
	// Command returns the command line that runs argv in a terminal.
	Command(entry *terminal.Entry, appID, title string, argv []string) ([]string, error)
	// Which returns the absolute path of a program.
	Which(name string) (string, error)
}

// SettingReader reads the terminal setting.
type SettingReader interface {
	// Get returns a setting's value.
	Get(ctx context.Context, key string) (settings.Value, error)
}

// Launcher opens the TUI of gofi serve in a terminal, and stops gofi serve, for the desktop's
// controls of it, such as the media controls.
type Launcher struct {
	// cfg holds desktop.terminal.
	cfg SettingReader
	// units runs the terminal.
	units Starter
	// terminals finds the terminal.
	terminals Terminals
	// stop stops gofi serve.
	stop func()
	// gofi is the gofi binary the terminal runs.
	gofi string
	// opened counts the terminals opened, which names their units.
	opened atomic.Uint64
}

// The terminal setting, the units of the terminals and their windows.
const (
	// terminalKey is the terminal the TUI opens in: "" for the user's default, a desktop entry
	// ID, or a command.
	terminalKey = "desktop.terminal"
	// entrySuffix ends a desktop entry ID.
	entrySuffix = ".desktop"
	// description is what a terminal's unit runs, as systemctl shows it.
	description = "gofi in a terminal"
	// appID is the terminal window's app ID, which a desktop matches to gofi's entry and icon.
	appID = "gofi"
	// title is the terminal window's title, gofi's name as its app ID is.
	title = appID
)

// The user's systemd manager runs the terminals, the finder finds them, gofi's settings name
// them, and the media controls raise and quit gofi serve through the launcher.
var (
	_ Starter       = systemd.User{}
	_ Terminals     = (*terminal.Finder)(nil)
	_ SettingReader = (*settings.Settings)(nil)
	_ mpris.App     = (*Launcher)(nil)
)

// New returns a launcher.
//
// Parameters:
//   - cfg: the settings, with desktop.terminal.
//   - units: runs the terminal as a user unit, such as [systemd.User].
//   - terminals: finds the terminal, such as a [terminal.Finder].
//   - gofi: the gofi binary the terminal runs, such as Self gives it.
//   - stop: stops gofi serve.
//
// Returns:
//   - *Launcher: the launcher.
func New(cfg SettingReader, units Starter, terminals Terminals, gofi string, stop func()) *Launcher {
	return &Launcher{cfg: cfg, units: units, terminals: terminals, stop: stop, gofi: gofi, opened: atomic.Uint64{}}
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

// OpenTUI opens a terminal running gofi, which opens the TUI of gofi serve. desktop.terminal
// chooses it: left empty, the terminal the user prefers, as the Default Terminal Execution
// Specification has it, a desktop entry ID, that terminal, and anything else, a command, after
// whose last word gofi comes.
//
// Parameters:
//   - ctx: bounds the read and the start.
//
// Returns:
//   - error: [terminal.ErrNotFound], or the read or start failure.
func (l *Launcher) OpenTUI(ctx context.Context) error {
	value, err := l.cfg.Get(ctx, terminalKey)
	if err != nil {
		return fmt.Errorf("read %s: %w", terminalKey, err)
	}

	argv, err := l.command(strings.TrimSpace(value.Text))
	if err != nil {
		return err
	}

	name := "app-gofi-" + strconv.Itoa(os.Getpid()) + "-" + strconv.FormatUint(l.opened.Add(1), 10) + ".service"

	err = l.units.StartTransient(ctx, name, description, argv)
	if err != nil {
		return fmt.Errorf("open %s: %w", argv[0], err)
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

// command returns the command line that opens gofi in the terminal a desktop.terminal value
// names.
//
// Parameters:
//   - choice: the value.
//
// Returns:
//   - []string: the command line.
//   - error: the failure to find the terminal.
func (l *Launcher) command(choice string) ([]string, error) {
	var (
		entry terminal.Entry
		err   error
	)

	switch {
	case choice == "":
		entry, err = l.terminals.Default()
	case strings.HasSuffix(choice, entrySuffix):
		entry, err = l.terminals.Find(choice)
	default:
		return l.custom(choice)
	}

	if err != nil {
		return nil, fmt.Errorf("find the terminal: %w", err)
	}

	argv, err := l.terminals.Command(&entry, appID, title, []string{l.gofi})
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", entry.Name, err)
	}

	return argv, nil
}

// custom returns the command line of a command desktop.terminal holds, with gofi after its last
// word.
//
// Parameters:
//   - choice: the command, such as konsole -e, which is not empty.
//
// Returns:
//   - []string: the command line.
//   - error: the failure to find its program.
func (l *Launcher) custom(choice string) ([]string, error) {
	words := strings.Fields(choice)

	program, err := l.terminals.Which(words[0])
	if err != nil {
		return nil, fmt.Errorf("find the terminal: %w", err)
	}

	return append(append([]string{program}, words[1:]...), l.gofi), nil
}
