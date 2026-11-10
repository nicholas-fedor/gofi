// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lineup

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
)

// lister is the lineup as one view lists from it, counting what that view lists.
type lister struct {
	// lineup holds the sources and their generations.
	lineup *Lineup
	// kind is what the view lists, which its tallies count.
	kind sourcelist.CountKind
}

// Add adds a new source in display order, as [Lineup.Add] does.
//
// Parameters:
//   - src: the source.
func (l lister) Add(src *source.Connection) {
	l.lineup.Add(src)
}

// Albums returns how many albums the source with key lists, once a listing has counted them.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - int: the count.
//   - bool: whether a listing has counted them.
func (l lister) Albums(key string) (int, bool) {
	return l.lineup.follower.Total(key)
}

// Bump starts a new generation and cancels the requests of the current one.
func (l lister) Bump() {
	l.lineup.Bump()
}

// Connection returns the source with key.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - source.Connection: the source.
//   - bool: whether the lineup lists it.
func (l lister) Connection(key string) (source.Connection, bool) {
	return l.lineup.follower.ByKey(key)
}

// Drop removes the source with key, as after its removal.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - bool: whether the active source changed.
func (l lister) Drop(key string) bool {
	return l.lineup.Drop(key)
}

// Generation returns the context and number of the current generation.
//
// Returns:
//   - [context.Context]: the generation's context.
//   - uint64: the generation.
func (l lister) Generation() (context.Context, uint64) {
	return l.lineup.Generation()
}

// MarkInSearch records whether a search of every source asks the source with key.
//
// Parameters:
//   - key: the key of the source.
//   - on: whether it is in search.
func (l lister) MarkInSearch(key string, on bool) {
	l.lineup.follower.MarkInSearch(key, on)
}

// Noted sets the status of the source with key from the outcome of a call made for it, such as a
// test.
//
// Parameters:
//   - key: the key of the source.
//   - err: the call's failure, or nil.
func (l lister) Noted(key string, err error) {
	l.lineup.Noted(key, err)
}

// Participants returns every source as a search participant, in display order.
//
// Returns:
//   - []search.Participant: the participants.
func (l lister) Participants() []search.Participant {
	return l.lineup.Participants()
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
func (l lister) Playlists(key string) (int, bool) {
	src, ok := l.lineup.follower.ByKey(key)
	if !ok {
		return 0, false
	}

	return l.lineup.follower.OwnTotal(&src)
}

// Refresh drops what the browser of the source with key keeps, so its listings are asked for
// again.
//
// Parameters:
//   - key: the source's key.
func (l lister) Refresh(key string) {
	l.lineup.follower.RefreshKey(key)
}

// Replace puts a source signed in to again or edited in its old connection's place, as
// [Lineup.Replace] does.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - bool: whether the source is the active one.
func (l lister) Replace(src *source.Connection) bool {
	return l.lineup.Replace(src)
}

// Report sets the status of a source from the outcome of a call made in a generation.
//
// Parameters:
//   - gen: the generation the call was made in.
//   - key: the source's key.
//   - err: the call's failure, or nil.
func (l lister) Report(gen uint64, key string, err error) {
	l.lineup.Report(gen, key, err)
}

// Sources returns every source as its card shows it, in display order.
//
// Returns:
//   - []sourcecard.Source: the sources.
func (l lister) Sources() []sourcecard.Source {
	listed := l.lineup.follower.All()
	shown := make([]sourcecard.Source, 0, len(listed))

	for i := range listed {
		src := &listed[i]

		shown = append(shown, sourcecard.Source{
			Test: src.Test, Err: src.Err, Key: src.Key, Name: src.Name, Kind: src.Kind, Label: src.Label,
			Host: src.Host, Status: src.Status, InSearch: src.InSearch, Local: src.Key == source.LocalKey,
		})
	}

	return shown
}

// Tallied records how many of what the view lists a source holds.
//
// Parameters:
//   - key: the source's key.
//   - total: how many it holds.
func (l lister) Tallied(key string, total int) {
	l.lineup.follower.Tallied(key, l.kind, total)
}
