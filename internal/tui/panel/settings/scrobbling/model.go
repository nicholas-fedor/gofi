// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobbling

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Linker reads how the scrobbling services are linked, as the Scrobbling section shows them, and
// unlinks them.
type Linker interface {
	// ScrobbleStatuses reports each service's link, account and queued plays.
	ScrobbleStatuses(ctx context.Context) ([]scrobble.Status, error)
	// UnlinkScrobble removes a service's credentials, its link and its queued plays.
	UnlinkScrobble(ctx context.Context, service string) error
}

// Reporter holds the scrobbler's latest report, as the TUI keeps it.
type Reporter interface {
	// Report returns the latest report, or the zero report before the first one.
	Report() scrobble.Report
}

// Deps is what the Scrobbling section reads and drives outside the Settings view.
//
// Each interface is nil for a TUI that has none.
type Deps struct {
	// Links reads how the scrobbling services are linked and unlinks them.
	Links Linker
	// Scrobble holds the scrobbler's latest report.
	Scrobble Reporter
	// ServiceName names a scrobbling service as the boards do, such as Last.fm.
	ServiceName func(service string) string
}

// State is the Scrobbling section, which holds the links it read and what it reads them with.
//
// It holds no lock, so only the update loop may use it. Its calls run outside the loop and hand
// their outcome back as messages for Update.
type State struct {
	// rt is how the section's work runs.
	rt *view.Runtime
	// host is the Settings view, which holds the settings the section shows.
	host pane.Host
	// deps is what the section reads and drives.
	deps Deps
	// links reports how the scrobbling services are linked, once read.
	links []scrobble.Status
}

// New returns the Scrobbling section, which reads nothing until LoadLinks is called.
//
// Parameters:
//   - rt: how the section's work runs.
//   - host: the Settings view, which holds the settings the section shows.
//   - deps: what the section reads and drives.
//
// Returns:
//   - *State: the section.
func New(rt *view.Runtime, host pane.Host, deps *Deps) *State {
	return &State{rt: rt, host: host, deps: *deps, links: nil}
}
