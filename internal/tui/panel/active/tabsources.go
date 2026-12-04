// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package active

import (
	"context"
	"errors"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TabSources is the sources as one tab or view that lists from them reads them, counting what
// that tab lists. It logs the failures the tab's calls report.
type TabSources struct {
	// sources holds the sources and their generations.
	sources *Sources
	// log receives the failures of the tab's calls.
	log *zerolog.Logger
	// title names the tab in the log, such as Tracks.
	title string
	// kind is what the tab lists, which its tallies count.
	kind sourcelist.CountKind
}

// The sources serve the tabs that list the active source.
var _ view.Catalog = (*TabSources)(nil)

// ForTab returns the sources as a tab or a view reads them, counting kind and logging the
// failures its calls report under title.
//
// Parameters:
//   - kind: what the tab or view lists, which its tallies count.
//   - log: receives the failures of its calls, or nil to log none.
//   - title: names the tab or view in the log, such as Tracks.
//
// Returns:
//   - *TabSources: the sources as the tab reads them.
func (s *Sources) ForTab(kind sourcelist.CountKind, log *zerolog.Logger, title string) *TabSources {
	if log == nil {
		nop := zerolog.Nop()

		log = &nop
	}

	return &TabSources{sources: s, kind: kind, log: log, title: title}
}

// Active returns the active source.
//
// Returns:
//   - source.Connection: the source.
//   - bool: whether there is one.
func (t *TabSources) Active() (source.Connection, bool) {
	return t.sources.Active()
}

// Add puts a server the user added among the sources, in display order.
//
// The active source stays active.
//
// Parameters:
//   - src: the server. A key already listed changes nothing.
func (t *TabSources) Add(src *source.Connection) {
	t.sources.add(src)
}

// Albums returns how many albums the source with key lists, once a listing has counted them.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - int: the count.
//   - bool: whether a listing has counted them.
func (t *TabSources) Albums(key string) (int, bool) {
	return t.sources.follower.Total(key)
}

// Bump starts a new generation and cancels the requests of the current one.
func (t *TabSources) Bump() {
	t.sources.Bump()
}

// Choices returns the sources a source menu offers: every source that lists albums, artists and
// tracks, each with how many albums it holds as far as gofi has counted. The sources that keep
// playlists alone are left out, by their [source.Connection.PlaylistsOnly] flag.
//
// Returns:
//   - []sourcelist.Choice: the sources, in display order.
func (t *TabSources) Choices() []sourcelist.Choice {
	all := t.sources.follower.All()
	entries := make([]sourcelist.Choice, 0, len(all))

	for i := range all {
		if !all[i].PlaylistsOnly {
			entries = append(entries, sourcelist.ChoiceOf(&all[i], t.sources.follower.Total))
		}
	}

	return entries
}

// Connection returns the source with key.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - source.Connection: the source.
//   - bool: whether it is listed.
func (t *TabSources) Connection(key string) (source.Connection, bool) {
	return t.sources.follower.ByKey(key)
}

// Drop removes the source with key, as after its removal.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - bool: whether the active source changed.
func (t *TabSources) Drop(key string) bool {
	return t.sources.drop(key)
}

// Generation returns the context and number of the current generation.
//
// Returns:
//   - [context.Context]: the generation's context.
//   - uint64: the generation.
func (t *TabSources) Generation() (context.Context, uint64) {
	return t.sources.Generation()
}

// MarkInSearch records whether a search of every source asks the source with key.
//
// Parameters:
//   - key: the key of the source.
//   - on: whether it is in search.
func (t *TabSources) MarkInSearch(key string, on bool) {
	t.sources.follower.MarkInSearch(key, on)
}

// Noted sets the status of the source with key from the outcome of a call made for it.
//
// The call runs outside the source's generations, as a test does. The current generation reports
// its outcome. It logs nothing.
//
// Parameters:
//   - key: the key of the source.
//   - err: the call's failure, or nil.
func (t *TabSources) Noted(key string, err error) {
	t.sources.Report(t.sources.gen, key, err)
}

// Participants returns every source as a search participant, in display order.
//
// Returns:
//   - []search.Participant: the Participants, in a new slice.
func (t *TabSources) Participants() []search.Participant {
	list := t.sources.follower.All()
	all := make([]search.Participant, 0, len(list))

	for i := range list {
		src := &list[i]

		all = append(all, search.Participant{
			Searcher: src.Searcher, Key: src.Key, Name: src.Name, InSearch: src.InSearch,
		})
	}

	return all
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
func (t *TabSources) Playlists(key string) (int, bool) {
	src, ok := t.sources.follower.ByKey(key)
	if !ok {
		return 0, false
	}

	return t.sources.follower.OwnTotal(&src)
}

// Replace puts a source signed in to again or edited in its old connection's place, as
// [sourcelist.Follower.Replace] does. The active source stays active, and an unlisted key changes
// nothing.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - bool: whether the source is the active one.
func (t *TabSources) Replace(src *source.Connection) bool {
	return t.sources.replace(src)
}

// Report sets the status of the source with key from the outcome of a call made for it in
// generation gen, and logs a failure of the current generation. A canceled call, and a source
// that offers no such listing, log nothing.
//
// Parameters:
//   - gen: the generation the call was made in.
//   - key: the source.
//   - err: the call's failure, or nil.
func (t *TabSources) Report(gen uint64, key string, err error) {
	_, current := t.sources.Generation()

	if err != nil && gen == current && !errors.Is(err, context.Canceled) && !errors.Is(err, errors.ErrUnsupported) {
		t.log.Warn().Err(err).Str("source", key).Str("tab", t.title).Msg("could not load")
	}

	t.sources.Report(gen, key, err)
}

// Sources returns every source as its card shows it, in display order.
//
// Returns:
//   - []sourcecard.Source: the sources.
func (t *TabSources) Sources() []sourcecard.Source {
	listed := t.sources.follower.All()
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

// Tallied records how many of what the tab lists a source holds.
//
// Parameters:
//   - key: the source's key.
//   - total: how many it holds.
func (t *TabSources) Tallied(key string, total int) {
	t.sources.follower.Tallied(key, t.kind, total)
}
