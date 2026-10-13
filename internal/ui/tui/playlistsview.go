// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/gofi"
)

// playlistsState is the state of the Playlists view: the source it lists, which it chooses apart
// from the active source of the Albums, Artists and Tracks views, its listing of that source's
// playlists, and the playlist detail that opens from it. Its requests run under a generation of
// their own, so switching the active source never cancels them, and choosing another playlist
// source or refreshing it cancels the requests before it.
type playlistsState struct {
	// parent is the context every generation's context derives from, such as the TUI's root
	// context.
	parent context.Context //nolint:containedctx // Every generation derives from the TUI's own lifetime.
	// ctx bounds the requests of the current generation.
	ctx context.Context //nolint:containedctx // A generation's requests stop together when the next one starts.
	// cancel ends ctx.
	cancel context.CancelFunc
	// key is the key of the source the view lists, or "" until the view first opens.
	key string
	// shelf is the listing of the source's playlists and the playlist detail.
	shelf shelf
	// gen counts the generations, starting at 1.
	gen uint64
}

// newPlaylistsState returns the Playlists view's state with no source chosen yet and its first
// generation started.
//
// Parameters:
//   - ctx: the context every generation derives from. Canceling it ends them all.
//
// Returns:
//   - *playlistsState: the state.
func newPlaylistsState(ctx context.Context) *playlistsState {
	genCtx, cancel := context.WithCancel(ctx)

	return &playlistsState{
		parent: ctx, ctx: genCtx, cancel: cancel, key: "", gen: 1,
		shelf: shelf{
			albums: newWindow[sources.Album](defaultPageSize), detail: nil, source: "", held: "",
			grid:      albumGrid{fetch: nil, size: gridSize{cols: 1, rows: 1}, top: 0, on: false},
			albumList: list{cursor: 0, offset: 0}, playlists: true, creates: false,
		},
	}
}

// bump starts a new generation and cancels the requests of the current one.
func (s *playlistsState) bump() {
	s.cancel()

	//nolint:fatcontext // Every generation derives from parent, never from the one before it.
	s.ctx, s.cancel = context.WithCancel(s.parent)
	s.gen++
}

// generation returns the current generation, for the requests made for the view's source.
//
// Returns:
//   - [context.Context]: bounds the generation's requests. It ends at the next bump.
//   - uint64: the generation, which answers carry so stale ones can be dropped.
func (s *playlistsState) generation() (context.Context, uint64) {
	return s.ctx, s.gen
}

// show lists another source from its first playlist: it names it, empties the listing, the
// cursor and the scroll position, closes the detail and starts a new generation. gofi's own
// playlists end with the row that creates one.
//
// Parameters:
//   - src: the source.
func (s *playlistsState) show(src *Source) {
	s.key, s.shelf.source, s.shelf.creates = src.Key, src.Name, src.Key == gofi.Name
	s.shelf.albums.reset()

	s.shelf.albumList = list{cursor: 0, offset: 0}
	s.shelf.detail = nil
	s.shelf.grid.top = 0
	s.bump()
}

// openShelf returns the shelf of the open view: the Playlists view's while it is open, and the
// Albums tab's otherwise.
//
// Returns:
//   - *shelf: the shelf.
func (vw *view) openShelf() *shelf {
	if vw.tab == tabPlaylists {
		return &vw.lists.shelf
	}

	return &vw.shelf
}

// playlistSources returns the sources the Playlists view lists, in the order of its source menu:
// gofi's own playlists first, then the sources that list albums as well, which are the servers,
// by name, and then the sources that keep playlists alone, which are the YouTube accounts, by
// name. The local files keep no playlists and are left out.
//
// Returns:
//   - []Source: the sources, in a new slice.
func (s *sourceSet) playlistSources() []Source {
	listed := make([]Source, 0, len(s.list)+1)
	if s.own != nil {
		listed = append(listed, *s.own)
	}

	for _, alone := range []bool{false, true} {
		for i := range s.list {
			if s.list[i].Lists != nil && s.list[i].PlaylistsOnly == alone {
				listed = append(listed, s.list[i])
			}
		}
	}

	return listed
}

// playlistSource returns the source the Playlists view lists under key.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - Source: the source.
//   - bool: false when no source the Playlists view lists has key.
func (s *sourceSet) playlistSource(key string) (Source, bool) {
	listed := s.playlistSources()

	index := slices.IndexFunc(listed, func(src Source) bool { return src.Key == key })
	if index < 0 {
		return Source{}, false
	}

	return listed[index], true
}

// countedPlaylists records how many playlists a source lists, once the Playlists view's listing
// has told.
//
// Parameters:
//   - key: the key of the source.
//   - total: the number of playlists.
func (s *sourceSet) countedPlaylists(key string, total int) {
	s.playlistTotals[key] = total
}

// playlistTotal returns how many playlists a source lists.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - int: the number of playlists, or 0 when it is not known.
//   - bool: whether a listing of the source's playlists has told it.
func (s *sourceSet) playlistTotal(key string) (int, bool) {
	n, ok := s.playlistTotals[key]

	return n, ok
}

// ownTotal returns the count a source's own listing gives it, which the sidebar and the Sources
// view show: how many albums it lists, or how many playlists for a source that keeps playlists
// alone, such as YouTube.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - int: the count, or 0 when it is not known.
//   - bool: whether a listing of the source has told it.
func (s *sourceSet) ownTotal(src *Source) (int, bool) {
	if src.PlaylistsOnly {
		return s.playlistTotal(src.Key)
	}

	return s.total(src.Key)
}

// noted sets the status of a source from the outcome of a call the Playlists view made for it,
// which runs under the view's own generation rather than the set's. The outcome of a canceled
// call says nothing about the source and is dropped, and so is one for gofi's own playlists,
// which are always there.
//
// Parameters:
//   - key: the key of the source.
//   - err: the call's error, or nil.
func (s *sourceSet) noted(key string, err error) {
	s.report(s.gen, key, err)
}

// refreshKey drops what the browser of the source with key keeps, when it keeps anything, so its
// listings are asked for again.
//
// Parameters:
//   - key: the key of the source.
func (s *sourceSet) refreshKey(key string) {
	src, ok := s.byKey(key)
	if !ok {
		return
	}

	if cached, ok := src.Browser.(interface{ Refresh() }); ok {
		cached.Refresh()
	}
}
