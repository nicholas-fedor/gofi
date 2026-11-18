// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
)

// Activity is the Sources view as the Library section reads it, for what the local files are doing.
type Activity interface {
	// Local returns what the local files are doing.
	Local() sourcecard.LocalActivity
}

// State is the Library section, which reads what the local files are doing.
//
// It holds no lock, so only the update loop may use it.
type State struct {
	// host is the Settings view, which holds the settings and writes their changes.
	host pane.Host
	// sources is the Sources view, or nil for a TUI that has none.
	sources Activity
}

// New returns the Library section.
//
// Parameters:
//   - host: the Settings view, which holds the settings and writes their changes.
//   - sources: the Sources view, or nil to show no folder's status.
//
// Returns:
//   - *State: the section.
func New(host pane.Host, sources Activity) *State {
	return &State{host: host, sources: sources}
}
