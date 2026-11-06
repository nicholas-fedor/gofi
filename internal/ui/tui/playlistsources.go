// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/source"
	playlistsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/playlists"
)

// ownName is what the Playlists view's source picker and source menu call gofi's own playlists,
// which no board shows.
const ownName = source.PlaylistsKey

// playlistSources returns the sources the Playlists view lists, in the order of its source menu.
// gofi's own playlists come first. The servers come next by name, which list albums as well. Last
// come the sources that keep playlists alone, the YouTube and SoundCloud accounts, by name. The
// local files keep no playlists and are left out.
//
// Returns:
//   - []source.Connection: the sources, in a new slice.
func (s *lineup) playlistSources() []source.Connection {
	listed := make([]source.Connection, 0, len(s.list)+1)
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

// ownTotal returns the count a source's own listing gives it, which its card in the Sources view
// shows. The count is how many albums it lists, or how many playlists for a source that keeps
// playlists alone, such as YouTube.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - int: the count, or 0 when it is not known.
//   - bool: whether a listing of the source has told it.
func (s *lineup) ownTotal(src *source.Connection) (int, bool) {
	if src.PlaylistsOnly {
		return s.playlistTotal(src.Key)
	}

	return s.total(src.Key)
}

// noted sets the status of a source from the outcome of a call made for it outside the lineup's
// generations, as the lineup's current generation reports it. The outcome of a canceled call says
// nothing about the source and is dropped. So is one for gofi's own playlists, which are always
// there.
//
// Parameters:
//   - key: the key of the source.
//   - err: the call's error, or nil.
func (s *lineup) noted(key string, err error) {
	s.report(s.gen, key, err)
}

// refreshKey drops what the browser of the source with key keeps, when it keeps anything. Its
// listings are then asked for again.
//
// Parameters:
//   - key: the key of the source.
func (s *lineup) refreshKey(key string) {
	src, ok := s.byKey(key)
	if !ok {
		return
	}

	if src.Refresh != nil {
		src.Refresh()
	}
}

// ownLibrary returns gofi's own playlists as the Playlists view and the Add to playlist menu edit
// them.
//
// Parameters:
//   - opts: the model's options.
//
// Returns:
//   - playlistsview.Library: the playlists, or nil while gofi keeps none.
//
//nolint:ireturn // A missing library must reach the view as a nil interface.
func ownLibrary(opts *modelOptions) playlistsview.Library {
	if opts.Playlists == nil {
		return nil
	}

	return opts.Playlists
}

// ownLists returns gofi's own lists: Favorites and Recently played while gofi keeps them, and the
// user's playlists.
//
// Parameters:
//   - opts: gofi's own playlists, or nil for none, and the favorites and the plays.
//
// Returns:
//   - *library.Lists: the lists, or nil without playlists.
func ownLists(opts *modelOptions) *library.Lists {
	if opts.Playlists == nil {
		return nil
	}

	return library.NewLists(opts.Playlists, opts.Favorites, opts.History)
}

// ownSource returns the source of gofi's own playlists, which the Playlists view lists first. It
// lists playlists alone, as lists lists them. It is always there, and has no covers.
//
// Parameters:
//   - lists: gofi's own lists, or nil for none.
//
// Returns:
//   - *source.Connection: the source, or nil without playlists.
func ownSource(lists *library.Lists) *source.Connection {
	if lists == nil {
		return nil
	}

	return &source.Connection{
		Browser: nil, Lists: lists, Searcher: nil, Link: nil, Art: nil,
		Artists: nil,
		Tracks:  nil, Open: nil, Seek: nil, Warm: nil, Report: nil, Live: false, Avail: nil, Refresh: nil, Test: nil,
		Err: nil,
		Key: source.PlaylistsKey, Name: ownName, Kind: source.PlaylistsKey, Host: "", Sorts: nil,
		Status: source.StatusConnected, InSearch: false, PlaylistsOnly: true,
	}
}

// playlistSources returns the sources the Playlists view lists, in the order of its source menu.
//
// Returns:
//   - []playlistsview.Source: the sources.
func (m *Model) playlistSources() []playlistsview.Source {
	listed := m.lineup.playlistSources()
	offered := make([]playlistsview.Source, 0, len(listed))

	for i := range listed {
		src := &listed[i]

		count, counted := m.lineup.playlistTotal(src.Key)

		offered = append(offered, playlistsview.Source{
			Lists: src.Lists, Warm: src.Warm, Refresh: src.Refresh, Key: src.Key, Name: src.Name, Count: count,
			Status: src.Status, Counted: counted,
		})
	}

	return offered
}
