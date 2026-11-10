// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// Playlists returns one page of the playlists the user may play: the user's own and the public
// ones of other users. The page is cut from the whole list one getPlaylists call returns, in
// the server's order. Each playlist's Ref is its ID, which [server.PlaylistTracks] and
// [server.Art] take. The listing's cover art IDs are kept for Art.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: the playlists, each with its owner, song count and length
//     when the server sends them, and how many the list holds.
//   - error: [catalog.ErrBadListQuery], or the call failure.
func (s *server) Playlists(
	ctx context.Context, query catalog.ListQuery,
) (catalog.Page[catalog.Playlist], error) {
	err := catalog.CheckListQuery(query)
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

	return catalog.Page[catalog.Playlist]{
		Items: catalog.Convert(catalog.PageItems(lists, query.Offset, query.Limit), s.playlist), Total: len(lists),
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
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	_, songs, err := s.client.Playlist(ctx, playlist)
	if err != nil {
		return nil, err
	}

	return catalog.Playable(songs, s.track), nil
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

// playlist turns a playlist into a listed playlist.
//
// Parameters:
//   - list: the playlist as the server describes it.
//
// Returns:
//   - catalog.Playlist: the playlist, whose Ref is its ID.
func (s *server) playlist(list *api.Playlist) catalog.Playlist {
	return catalog.Playlist{
		Source: s.key, Ref: list.ID, Title: list.Name, Owner: list.Owner, Count: list.SongCount,
		Duration: list.Length(),
	}
}
