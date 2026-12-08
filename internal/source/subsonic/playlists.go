// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// Playlists returns one page of the playlists the user may play: the user's own and the public ones
// of other users. getPlaylists takes no order and no page. Its one call returns the whole list.
//
// The page is cut from it once gofi has sorted it in the query's order. Each playlist's Ref is its
// ID, which opens the playlist's tracks and fetches its cover art. The listing's cover art IDs are
// kept for fetching the art.
//
// See https://opensubsonic.netlify.app/docs/endpoints/getplaylists/ for the call, and
// https://opensubsonic.netlify.app/docs/responses/playlist/ for the created, changed and
// songCount fields the orders read.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page and its order, one of the four the server lists in.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: the playlists, each with its owner, song count and length
//     when the server sends them, and how many the list holds.
//   - error: [catalog.ErrBadListQuery] or [catalog.ErrUnsupportedSort] before any call, or the
//     call failure.
func (s *server) Playlists(
	ctx context.Context, query catalog.PlaylistQuery,
) (catalog.Page[catalog.Playlist], error) {
	err := catalog.CheckPlaylistQuery(query, playlistSorts())
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	lists, err := s.client.Playlists(ctx)
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	s.keepCovers(lists)

	sorted, err := catalog.SortPlaylists(catalog.Convert(lists, s.datedPlaylist), query)
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	return catalog.Page[catalog.Playlist]{
		Items: catalog.PageItems(sorted, query.Offset, query.Limit), Total: len(lists),
	}, nil
}

// PlaylistTracks returns a playlist's songs in playlist order, through one getPlaylist call.
// Each track's Ref is its song ID, as an album's tracks' are.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - playlist: the playlist ID.
//
// Returns:
//   - []catalog.Track: the playable songs as tracks.
//   - error: [api.ErrNotFound] for a playlist the server does not have, or the call
//     failure.
func (s *server) PlaylistTracks(ctx context.Context, playlist string) ([]catalog.Track, error) {
	return songTracks(ctx, s, playlist, s.client.Playlist)
}

// datedPlaylist turns a playlist into a listed playlist with the dates the orders read.
//
// Parameters:
//   - list: the playlist as the server describes it.
//
// Returns:
//   - catalog.DatedPlaylist: the playlist, with when it was created and last changed.
func (s *server) datedPlaylist(list *api.Playlist) catalog.DatedPlaylist {
	return catalog.DatedPlaylist{Created: list.Added(), Changed: list.Updated(), Playlist: s.playlist(list)}
}

// coverID returns the cover art ID of an album or a playlist. For a playlist whose ID is ref, it
// is the one the last playlist listing gave it. Otherwise it is ref itself. getCoverArt takes
// that for an album, and for a playlist on Navidrome.
//
// Parameters:
//   - ref: the album's or the playlist's Ref.
//
// Returns:
//   - string: the cover art ID.
func (s *server) coverID(ref string) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	if cover, ok := s.covers[ref]; ok {
		return cover
	}

	return ref
}

// keepCovers records the cover art ID of each listed playlist whose ID getCoverArt might not
// take. A playlist's cover art ID then comes from the last listing.
//
// Parameters:
//   - lists: the listed playlists.
func (s *server) keepCovers(lists []api.Playlist) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range lists {
		if lists[i].CoverArt != "" && lists[i].CoverArt != lists[i].ID {
			s.covers[lists[i].ID] = lists[i].CoverArt
		}
	}
}

// playlist turns a playlist into a listed playlist. It is read-only when the server says so, or
// when another user owns it, since only a playlist's owner may change it on a Subsonic server.
//
// Parameters:
//   - list: the playlist as the server describes it.
//
// Returns:
//   - catalog.Playlist: the playlist, whose Ref is its ID.
func (s *server) playlist(list *api.Playlist) catalog.Playlist {
	theirs := s.user != "" && list.Owner != "" && list.Owner != s.user

	return catalog.Playlist{
		Source: s.key, Ref: list.ID, Title: list.Name, Owner: list.Owner, Count: list.SongCount,
		Duration: list.Length(), Smart: false, ReadOnly: list.Readonly || theirs,
	}
}

// playlistSorts returns the orders a Subsonic server's playlists list in, in menu order: the newest
// first, which is the default, then by name, the latest change first and the most songs first.
// gofi sorts them itself from the whole list getPlaylists returns.
//
// Returns:
//   - []catalog.PlaylistSort: the orders, in a new slice.
func playlistSorts() []catalog.PlaylistSort {
	return []catalog.PlaylistSort{
		catalog.PlaylistAdded, catalog.PlaylistName, catalog.PlaylistChanged, catalog.PlaylistTracks,
	}
}
