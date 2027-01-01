// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcelist

import (
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// ownName is what the Playlists view's source picker and source menu call gofi's own playlists,
// which no board shows.
const ownName = source.PlaylistsKey

// Own takes gofi's own lists, which the Playlists view lists first as one source.
//
// It lists playlists alone, is always there, and has no covers.
//
// Parameters:
//   - lists: gofi's own lists, or nil while gofi keeps none.
//   - sorts: the orders the lists offer, in menu order, the default first.
func (f *Follower) Own(lists source.PlaylistBrowser, sorts []catalog.PlaylistSort) {
	f.own = ownSource(lists, sorts)
}

// PlaylistSources returns the sources the Playlists view lists, in the order of its source menu.
//
// gofi's own playlists come first, then the servers by name, which list albums as well, and last
// the sources that keep playlists alone, the YouTube and SoundCloud accounts, by name. The local
// files keep no playlists and are left out.
//
// Returns:
//   - []source.Connection: the sources, in a new slice.
func (f *Follower) PlaylistSources() []source.Connection {
	listed := make([]source.Connection, 0, len(f.list)+1)
	if f.own != nil {
		listed = append(listed, *f.own)
	}

	for _, alone := range []bool{false, true} {
		for i := range f.list {
			if f.list[i].Lists != nil && f.list[i].PlaylistsOnly == alone {
				listed = append(listed, f.list[i])
			}
		}
	}

	return listed
}

// ownSource returns the source of gofi's own playlists, which the Playlists view lists first.
//
// It lists playlists alone, is always there, and has no covers.
//
// Parameters:
//   - lists: gofi's own lists, or nil for none.
//   - sorts: the orders the lists offer, in menu order, the default first.
//
// Returns:
//   - *source.Connection: the source, or nil without playlists.
func ownSource(lists source.PlaylistBrowser, sorts []catalog.PlaylistSort) *source.Connection {
	if lists == nil {
		return nil
	}

	return &source.Connection{
		Browser: nil, Lists: lists, Editor: nil, Searcher: nil, Link: nil, Art: nil, Artists: nil, Tracks: nil,
		Open: nil, Seek: nil, Warm: nil, Report: nil, Live: false, Avail: nil, File: nil,
		PlayCount: nil, Lyrics: nil, Genres: nil, Decades: nil, Refresh: nil, Mirror: nil, Stars: nil,
		Check: nil, Test: nil, ServiceStatus: nil, Err: nil,
		Key: source.PlaylistsKey, Revision: 0, Since: time.Time{}, Name: ownName, Kind: source.PlaylistsKey, Label: "",
		Host: "", Sorts: nil, Reversible: nil, ArtistSorts: nil, TrackSorts: nil, PlaylistSorts: slices.Clone(sorts),
		Paging: catalog.Paging{Rows: 0, Local: true}, Status: source.StatusConnected, InSearch: false,
		PlaylistsOnly: true,
	}
}
