// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lineup

import (
	"context"
	"errors"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Tab is the lineup as a tab that lists the active source reads it, counting what that tab
// lists. It logs the failures the tab's calls report.
type Tab struct {
	lister

	// log receives the failures of the tab's calls.
	log *zerolog.Logger
	// title names the tab in the log, such as Tracks.
	title string
}

// The lineup serves the tabs that list the active source.
var _ view.Catalog = Tab{lineup: nil, kind: sourcelist.CountTracks, log: nil, title: ""}

// Tab returns the lineup as a tab or a view reads it, counting kind and logging the failures its
// calls report under title.
//
// Parameters:
//   - kind: what the tab or view lists, which its tallies count.
//   - log: receives the failures of its calls, or nil to log none.
//   - title: names the tab or view in the log, such as Tracks.
//
// Returns:
//   - Tab: the lineup as the tab reads it.
func (s *Lineup) Tab(kind sourcelist.CountKind, log *zerolog.Logger, title string) Tab {
	if log == nil {
		nop := zerolog.Nop()

		log = &nop
	}

	return Tab{lineup: s, kind: kind, log: log, title: title}
}

// Active returns the active source.
//
// Returns:
//   - source.Connection: the source.
//   - bool: whether there is one.
func (l Tab) Active() (source.Connection, bool) {
	return l.lineup.Active()
}

// Choices returns the sources a source menu offers: every source that lists albums, artists and
// tracks, each with how many albums it holds as far as gofi has counted. The sources that keep
// playlists alone are left out, by their [source.Connection.PlaylistsOnly] flag.
//
// Returns:
//   - []sourcelist.Choice: the sources, in the lineup's order.
func (l Tab) Choices() []sourcelist.Choice {
	all := l.lineup.follower.All()
	entries := make([]sourcelist.Choice, 0, len(all))

	for i := range all {
		if !all[i].PlaylistsOnly {
			entries = append(entries, sourcelist.ChoiceOf(&all[i], l.lineup.follower.Total))
		}
	}

	return entries
}

// Report sets the status of the source with key from the outcome of a call made for it in
// generation gen, and logs a failure of the current generation. A canceled call, and a source
// that offers no such listing, log nothing.
//
// Parameters:
//   - gen: the generation the call was made in.
//   - key: the source.
//   - err: the call's failure, or nil.
func (l Tab) Report(gen uint64, key string, err error) {
	_, current := l.lineup.Generation()

	if err != nil && gen == current && !errors.Is(err, context.Canceled) && !errors.Is(err, errors.ErrUnsupported) {
		l.log.Warn().Err(err).Str("source", key).Str("tab", l.title).Msg("could not load")
	}

	l.lineup.Report(gen, key, err)
}
