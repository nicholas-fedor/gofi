// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package desktop

import (
	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Deps is what the Desktop section reads outside the Settings view.
//
// Each is nil, or the zero value, for a TUI that has none.
type Deps struct {
	// Probe checks the desktop's notification service.
	Probe doctor.DesktopProbe
	// Terminals finds the terminals the Terminal picker offers, or is nil to offer none.
	Terminals TerminalFinder
	// Platform is what the system supports, which decides the section's rows.
	Platform platform.Features
}

// State is the Desktop section, which holds the desktop check and the terminals it read.
//
// It holds no lock, so only the update loop may use it. Its calls run outside the loop and hand
// their outcome back as messages for Update.
type State struct {
	// rt is how the section's work runs.
	rt *view.Runtime
	// host is the Settings view, which holds the settings, the open menu, and the edited field.
	host pane.Host
	// deps is what the section reads.
	deps Deps
	// check is the desktop check, once it ran.
	check desktopCheck
	// terminals are the terminals the Terminal picker offers, once read.
	terminals terminalChoices
}

// desktopCheck is the doctor's check of the desktop, which the Desktop section shows.
type desktopCheck struct {
	// check is the outcome, once it ran.
	check doctor.Check
	// asked reports whether the check was started.
	asked bool
	// done reports whether the check ended.
	done bool
}

// New returns the Desktop section, which reads nothing until Show is called.
//
// Parameters:
//   - rt: how the section's work runs.
//   - host: the Settings view, which holds the settings, the open menu, and the edited field.
//   - deps: what the section reads.
//
// Returns:
//   - *State: the section.
func New(rt *view.Runtime, host pane.Host, deps *Deps) *State {
	unchecked := doctor.Check{Err: nil, Name: "", Detail: "", Warn: ""}

	return &State{
		rt: rt, host: host, deps: *deps, check: desktopCheck{check: unchecked, asked: false, done: false},
		terminals: terminalChoices{preferred: "", found: nil, asked: false},
	}
}
