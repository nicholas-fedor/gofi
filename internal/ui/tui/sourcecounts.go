// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/roster"
)

// countKind is what a source's count counts: its albums, artists, tracks or playlists.
type countKind int

// sourceCount names one count of one source.
type sourceCount struct {
	// key is the key of the source.
	key string
	// kind is what the count counts.
	kind countKind
}

// The kinds a source's listings count.
const (
	// kindAlbums counts the albums a source lists.
	kindAlbums countKind = iota + 1
	// kindArtists counts the artists a source lists.
	kindArtists
	// kindTracks counts the tracks a source lists.
	kindTracks
	// kindPlaylists counts the playlists a source lists.
	kindPlaylists
)

// tallied records how many of a kind a source lists, once a listing of them has told: a page
// reported the total, or the listing reached its end.
//
// Parameters:
//   - key: the key of the source.
//   - kind: what the listing lists.
//   - total: how many it holds.
func (s *sourceSet) tallied(key string, kind countKind, total int) {
	s.counts[sourceCount{key: key, kind: kind}] = total
}

// tally returns how many of a kind a source lists.
//
// Parameters:
//   - key: the key of the source.
//   - kind: what to count.
//
// Returns:
//   - int: the count, or 0 when it is not known.
//   - bool: whether a listing of the source has told it.
func (s *sourceSet) tally(key string, kind countKind) (int, bool) {
	n, ok := s.counts[sourceCount{key: key, kind: kind}]

	return n, ok
}

// forget drops every count of a source, as when it is removed or connected again.
//
// Parameters:
//   - key: the key of the source.
func (s *sourceSet) forget(key string) {
	for _, kind := range []countKind{kindAlbums, kindArtists, kindTracks, kindPlaylists} {
		delete(s.counts, sourceCount{key: key, kind: kind})
	}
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
	return s.tally(key, kindAlbums)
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
	return s.tally(key, kindPlaylists)
}

// sidebarCount returns the count the sidebar shows for a source while the open view counts kind.
// A source that keeps playlists alone, such as YouTube, counts nothing but its playlists.
//
// Parameters:
//   - src: the source.
//   - kind: what the open view counts.
//
// Returns:
//   - int: the count, or 0 when it is not known.
//   - bool: whether the sidebar shows a count.
func (s *sourceSet) sidebarCount(src *roster.Source, kind countKind) (int, bool) {
	if src.PlaylistsOnly && kind != kindPlaylists {
		return 0, false
	}

	return s.tally(src.Key, kind)
}

// countKind returns what the sidebar counts for each source while vw shows: the artists in the
// Artists view, the albums in the Albums view and an album's detail, the tracks in the Tracks
// view, and the playlists in the Playlists view and a playlist's detail. The views that list no
// one kind, the Queue, Radio and Sources views and the views that show in the open view's place,
// such as Search, Now playing and Settings, count albums.
//
// Returns:
//   - countKind: what to count.
func (vw *view) countKind() countKind {
	if tabHidden(vw) {
		return kindAlbums
	}

	switch vw.tab {
	case tabArtists:
		return kindArtists
	case tabTracks:
		return kindTracks
	case tabPlaylists:
		return kindPlaylists
	default:
		// The Albums, Queue, Radio and Sources views count albums.
		return kindAlbums
	}
}

// countsOf returns the counts a source's listings reported, by what they count, leaving out the
// listings that reported no size.
//
// Parameters:
//   - totals: the listings' sizes.
//
// Returns:
//   - map[countKind]int: how many of each kind the source holds, for each listing that reported
//     its size.
func countsOf(totals sources.Totals) map[countKind]int {
	counts := make(map[countKind]int)

	keepTotal(counts, kindAlbums, totals.Albums)
	keepTotal(counts, kindArtists, totals.Artists)
	keepTotal(counts, kindTracks, totals.Tracks)

	return counts
}

// keepTotal records a listing's size in counts, unless the listing did not report it.
//
// Parameters:
//   - counts: the counts to add to.
//   - kind: what the listing lists.
//   - total: the size it reported, or [media.TotalUnknown].
func keepTotal(counts map[countKind]int, kind countKind, total int) {
	if total != media.TotalUnknown {
		counts[kind] = total
	}
}
