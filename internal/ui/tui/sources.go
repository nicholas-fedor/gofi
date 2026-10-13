// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// Source is one source the TUI browses and searches: the local files, one server or YouTube
// account, or gofi's own playlists.
type Source struct {
	// Browser lists the source's albums. A server's browser keeps its answers in a cache that
	// [sourceSet.refresh] empties. A server that could not be connected gets a browser whose
	// every call fails with Err. gofi's own playlists have none.
	Browser sources.Browser
	// Lists lists the source's playlists for the Playlists view, or is nil for a source that keeps
	// none, such as the local files. A server that could not be connected lists them through a
	// browser whose every call fails with Err, so it still shows in the Playlists view.
	Lists sources.PlaylistBrowser
	// Searcher answers the source's searches. A server that could not be connected gets a
	// searcher whose every call fails with Err.
	Searcher search.Searcher
	// Art fetches the covers of the source's albums: the local files' catalog, or the server
	// itself rather than its cached browser. A server that could not be connected has none, so
	// its albums show the art placeholder.
	Art sources.ArtFetcher
	// Err is why the server could not be connected, or nil.
	Err error
	// Key is the key the source is registered under in a [sources.Registry], such as "local" or
	// "navidrome:3".
	Key string
	// Name is what the sidebar calls the source, such as "Local" or "attic".
	Name string
	// Kind is the kind of source, such as "local" or "subsonic".
	Kind string
	// Host is the host name of a server, such as music.home.lan, without its scheme, port, path,
	// user or query, or "" for the local files and a server whose address names none.
	Host string
	// Sorts are the album orders the source lists in, in the sort menu's order. A source that
	// names none lists in [sources.SortAdded] only.
	Sorts []sources.AlbumSort
	// Status is what the sidebar says about the source.
	Status Status
	// InSearch reports whether a search of every source asks this one.
	InSearch bool
	// PlaylistsOnly reports whether the source keeps playlists alone, as YouTube and gofi's own
	// playlists do, so the Albums, Artists and Tracks views and their source menus leave it out.
	PlaylistsOnly bool
}

// Status is what the sidebar says about a source, given the outcome of its last call.
type Status int

// sourceSet holds the sources the TUI lists, which one is active, and the generation of the
// requests made for it. A source switch or a refresh starts a new generation, which cancels
// the requests of the one before it. Answers that come back for an old generation are stale.
//
// A sourceSet holds no lock, so only the update loop may use it. Work that runs outside the
// loop takes the generation's context and number with it, and hands its outcome back to the
// loop as a message.
type sourceSet struct {
	// parent is the context every generation's context derives from, such as the TUI's root
	// context.
	parent context.Context //nolint:containedctx // Every generation derives from the TUI's own lifetime.
	// ctx bounds the requests of the current generation.
	ctx context.Context //nolint:containedctx // A generation's requests stop together when the next one starts.
	// cancel ends ctx.
	cancel context.CancelFunc
	// totals holds how many albums each source lists, by key, once a listing has told.
	totals map[string]int
	// playlistTotals holds how many playlists each source lists, by key, once the Playlists
	// view's listing has told.
	playlistTotals map[string]int
	// own is gofi's own playlists, which the Playlists view lists first, or nil without them. It
	// is no source of the sidebar, the search or the views that list albums.
	own *Source
	// list holds the sources, the local files first and then the servers by name.
	list []Source
	// index is the position of the active source in list.
	index int
	// gen counts the generations, starting at 1.
	gen uint64
}

// The statuses of a source.
const (
	// StatusConnected means the source answered its last call, or holds the local files.
	StatusConnected Status = iota + 1
	// StatusUnchecked means nothing has been asked of the server yet. Every server starts with
	// it, because the TUI contacts none at startup.
	StatusUnchecked
	// StatusSignIn means the server refused its credentials, or they are missing.
	StatusSignIn
	// StatusOffline means the server could not be reached, or failed in some other way.
	StatusOffline
)

// newSourceSet returns the set of sources, with the first one active and its first generation
// started.
//
// Parameters:
//   - ctx: the context every generation derives from. Canceling it ends them all.
//   - list: the sources in display order, which the set copies.
//
// Returns:
//   - *sourceSet: the set.
func newSourceSet(ctx context.Context, list []Source) *sourceSet {
	genCtx, cancel := context.WithCancel(ctx)

	return &sourceSet{
		parent: ctx, ctx: genCtx, cancel: cancel, totals: map[string]int{}, playlistTotals: map[string]int{},
		own: nil, list: slices.Clone(list), index: 0, gen: 1,
	}
}

// activate makes the source with key active and starts a new generation, even when that source
// is active already, so a new listing of it, such as one artist's albums, cancels the requests
// of the listing before it.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - bool: false, changing nothing, when the set holds no source with key.
func (s *sourceSet) activate(key string) bool {
	index := slices.IndexFunc(s.list, func(src Source) bool { return src.Key == key })
	if index < 0 {
		return false
	}

	s.index = index
	s.bump()

	return true
}

// active returns the active source.
//
// Returns:
//   - Source: the source.
//   - bool: false when the set holds no source.
func (s *sourceSet) active() (Source, bool) {
	if len(s.list) == 0 {
		return Source{}, false
	}

	return s.list[s.index], true
}

// all returns every source, in display order.
//
// Returns:
//   - []Source: the sources, in a new slice.
func (s *sourceSet) all() []Source {
	return slices.Clone(s.list)
}

// bump starts a new generation and cancels the requests of the current one.
func (s *sourceSet) bump() {
	s.cancel()

	//nolint:fatcontext // Every generation derives from parent, never from the one before it.
	s.ctx, s.cancel = context.WithCancel(s.parent)
	s.gen++
}

// byKey returns the source with key, such as the source a search result comes from.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - Source: the source.
//   - bool: false when the set holds no source with key.
func (s *sourceSet) byKey(key string) (Source, bool) {
	index := slices.IndexFunc(s.list, func(src Source) bool { return src.Key == key })
	if index < 0 {
		return Source{}, false
	}

	return s.list[index], true
}

// choose makes the source with key active, when it lists albums. It starts a new generation when
// the active source changes.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - bool: whether the active source changed. Choosing the active source, a source that keeps
//     playlists alone, or a key the set does not hold, changes nothing.
func (s *sourceSet) choose(key string) bool {
	index := slices.IndexFunc(s.list, func(src Source) bool { return src.Key == key })
	if index < 0 || index == s.index || s.list[index].PlaylistsOnly {
		return false
	}

	s.index = index
	s.bump()

	return true
}

// counted records how many albums a source lists, once its listing has told.
//
// Parameters:
//   - key: the key of the source.
//   - total: the number of albums.
func (s *sourceSet) counted(key string, total int) {
	s.totals[key] = total
}

// generation returns the current generation, for the requests made for the active source.
//
// Returns:
//   - [context.Context]: bounds the generation's requests. It ends at the next bump.
//   - uint64: the generation, which answers carry so stale ones can be dropped.
func (s *sourceSet) generation() (context.Context, uint64) {
	return s.ctx, s.gen
}

// next makes the source after the active one active, wrapping around to the first and passing
// over the sources that keep playlists alone. It starts a new generation when the active source
// changes.
//
// Returns:
//   - bool: whether the active source changed, which needs two sources or more that list albums.
func (s *sourceSet) next() bool {
	return s.step(1)
}

// participants returns every source as a search participant, in display order.
//
// Returns:
//   - []search.Participant: the participants, in a new slice.
func (s *sourceSet) participants() []search.Participant {
	all := make([]search.Participant, 0, len(s.list))

	for i := range s.list {
		src := &s.list[i]

		all = append(all, search.Participant{
			Searcher: src.Searcher, Key: src.Key, Name: src.Name, InSearch: src.InSearch,
		})
	}

	return all
}

// position returns where the active source sits in display order.
//
// Returns:
//   - int: the position, or 0 when the set holds no source.
func (s *sourceSet) position() int {
	return s.index
}

// previous makes the source before the active one active, wrapping around to the last and
// passing over the sources that keep playlists alone. It starts a new generation when the active
// source changes.
//
// Returns:
//   - bool: whether the active source changed, which needs two sources or more that list albums.
func (s *sourceSet) previous() bool {
	return s.step(-1)
}

// refresh drops what the active source's browser keeps, when it keeps anything, and starts a
// new generation, so the listing is asked for again.
func (s *sourceSet) refresh() {
	src, ok := s.active()
	if ok {
		if cached, ok := src.Browser.(interface{ Refresh() }); ok {
			cached.Refresh()
		}
	}

	s.bump()
}

// report sets the status of a source from the outcome of a call made for it. The outcome of a
// call from an old generation, or of a canceled call, says nothing about the source and is
// dropped.
//
// Parameters:
//   - gen: the generation the call was made in.
//   - key: the key of the source.
//   - err: the call's error, or nil.
func (s *sourceSet) report(gen uint64, key string, err error) {
	if gen != s.gen || errors.Is(err, context.Canceled) {
		return
	}

	for i := range s.list {
		if s.list[i].Key == key {
			s.list[i].Status = statusOf(err)

			return
		}
	}
}

// step moves the active source by one place among the sources that list albums, wrapping around
// at either end, and starts a new generation.
//
// Parameters:
//   - by: 1 to move forward, or -1 to move back.
//
// Returns:
//   - bool: whether the active source changed, which needs two sources or more that list albums.
func (s *sourceSet) step(by int) bool {
	n := len(s.list)

	for at, moves := s.index, 1; moves < n; moves++ {
		at = (at + by + n) % n
		if s.list[at].PlaylistsOnly {
			continue
		}

		s.index = at
		s.bump()

		return true
	}

	return false
}

// total returns how many albums a source lists.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - int: the number of albums, or 0 when it is not known.
//   - bool: whether a listing of the source has told it.
func (s *sourceSet) total(key string) (int, bool) {
	n, ok := s.totals[key]

	return n, ok
}
