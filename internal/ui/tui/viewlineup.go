// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/search"
	searchview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/search"
)

// viewLineup is the lineup as one view lists from it, counting what that view lists.
type viewLineup struct {
	// lineup holds the sources and their generations.
	lineup *lineup
	// kind is what the view lists, which its tallies count.
	kind countKind
}

// The lineup serves every view that lists from the sources.
var (
	_ searchview.Lineup = viewLineup{lineup: nil, kind: kindAlbums}
)

// Bump starts a new generation and cancels the requests of the current one.
func (l viewLineup) Bump() {
	l.lineup.bump()
}

// Connection returns the source with key.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - source.Connection: the source.
//   - bool: whether the lineup lists it.
func (l viewLineup) Connection(key string) (source.Connection, bool) {
	return l.lineup.byKey(key)
}

// Generation returns the context and number of the current generation.
//
// Returns:
//   - [context.Context]: the generation's context.
//   - uint64: the generation.
func (l viewLineup) Generation() (context.Context, uint64) {
	return l.lineup.generation()
}

// Participants returns every source as a search participant, in display order.
//
// Returns:
//   - []search.Participant: the participants.
func (l viewLineup) Participants() []search.Participant {
	return l.lineup.participants()
}

// Refresh drops what the browser of the source with key keeps, so its listings are asked for
// again.
//
// Parameters:
//   - key: the source's key.
func (l viewLineup) Refresh(key string) {
	l.lineup.refreshKey(key)
}

// Report sets the status of a source from the outcome of a call made in a generation.
//
// Parameters:
//   - gen: the generation the call was made in.
//   - key: the source's key.
//   - err: the call's failure, or nil.
func (l viewLineup) Report(gen uint64, key string, err error) {
	l.lineup.report(gen, key, err)
}

// Tallied records how many of what the view lists a source holds.
//
// Parameters:
//   - key: the source's key.
//   - total: how many it holds.
func (l viewLineup) Tallied(key string, total int) {
	l.lineup.tallied(key, l.kind, total)
}
