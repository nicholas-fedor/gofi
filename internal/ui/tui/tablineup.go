// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/source"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// tabLineup is the lineup as a tab that lists the active source reads it, counting what that tab
// lists. It logs the failures the tab's calls report.
type tabLineup struct {
	viewLineup

	// log receives the failures of the tab's calls.
	log *zerolog.Logger
	// title names the tab in the log, such as Tracks.
	title string
}

// The lineup serves the tabs that list the active source.
var _ tuiview.Catalog = tabLineup{lineup: nil, kind: kindTracks, log: nil, title: ""}

// Active returns the active source.
//
// Returns:
//   - source.Connection: the source.
//   - bool: whether there is one.
func (l tabLineup) Active() (source.Connection, bool) {
	return l.lineup.active()
}

// Choices returns the sources a source menu offers: every source but those that list playlists
// alone, each with how many albums it holds as far as gofi has counted.
//
// Returns:
//   - []tuiview.Choice: the sources, in the lineup's order.
func (l tabLineup) Choices() []tuiview.Choice {
	return libraryEntries(l.lineup)
}

// Report sets the status of the source with key from the outcome of a call made for it in
// generation gen, and logs a failure of the current generation. A canceled call, and a source
// that offers no such listing, log nothing.
//
// Parameters:
//   - gen: the generation the call was made in.
//   - key: the source.
//   - err: the call's failure, or nil.
func (l tabLineup) Report(gen uint64, key string, err error) {
	_, current := l.lineup.generation()

	if err != nil && gen == current && !errors.Is(err, context.Canceled) && !errors.Is(err, errors.ErrUnsupported) {
		l.log.Warn().Err(err).Str("source", key).Str("tab", l.title).Msg("could not load")
	}

	l.lineup.report(gen, key, err)
}
