// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/sourcecard"
	searchview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/search"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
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
	_ searchview.Lineup  = viewLineup{lineup: nil, kind: kindAlbums}
	_ sourcesview.Lineup = viewLineup{lineup: nil, kind: kindAlbums}
)

// Albums returns how many albums the source with key lists, once a listing has counted them.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - int: the count.
//   - bool: whether a listing has counted them.
func (l viewLineup) Albums(key string) (int, bool) {
	return l.lineup.total(key)
}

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

// Drop removes the source with key, as after its removal.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - bool: whether the active source changed.
func (l viewLineup) Drop(key string) bool {
	return l.lineup.drop(key)
}

// Generation returns the context and number of the current generation.
//
// Returns:
//   - [context.Context]: the generation's context.
//   - uint64: the generation.
func (l viewLineup) Generation() (context.Context, uint64) {
	return l.lineup.generation()
}

// MarkInSearch records whether a search of every source asks the source with key.
//
// Parameters:
//   - key: the key of the source.
//   - on: whether it is in search.
func (l viewLineup) MarkInSearch(key string, on bool) {
	l.lineup.markInSearch(key, on)
}

// Noted sets the status of the source with key from the outcome of a call made for it, such as a
// test.
//
// Parameters:
//   - key: the key of the source.
//   - err: the call's failure, or nil.
func (l viewLineup) Noted(key string, err error) {
	l.lineup.noted(key, err)
}

// Participants returns every source as a search participant, in display order.
//
// Returns:
//   - []search.Participant: the participants.
func (l viewLineup) Participants() []search.Participant {
	return l.lineup.participants()
}

// Playlists returns how many playlists the source with key keeps, as its own listing counts them,
// once a listing has counted them.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - int: the count.
//   - bool: whether a listing has counted them.
func (l viewLineup) Playlists(key string) (int, bool) {
	src, ok := l.lineup.byKey(key)
	if !ok {
		return 0, false
	}

	return l.lineup.ownTotal(&src)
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

// Sources returns every source as its card shows it, in display order.
//
// Returns:
//   - []sourcecard.Source: the sources.
func (l viewLineup) Sources() []sourcecard.Source {
	listed := l.lineup.list
	shown := make([]sourcecard.Source, 0, len(listed))

	for i := range listed {
		src := &listed[i]

		shown = append(shown, sourcecard.Source{
			Test: src.Test, Err: src.Err, Key: src.Key, Name: src.Name, Kind: src.Kind, Host: src.Host,
			Status: src.Status, InSearch: src.InSearch, Local: src.Key == source.LocalKey,
		})
	}

	return shown
}

// Tallied records how many of what the view lists a source holds.
//
// Parameters:
//   - key: the source's key.
//   - total: how many it holds.
func (l viewLineup) Tallied(key string, total int) {
	l.lineup.tallied(key, l.kind, total)
}
