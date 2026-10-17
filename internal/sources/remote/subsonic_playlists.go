// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// Playlists returns one page of the playlists the user may play, the user's own and the public
// ones of other users, cut from the whole list one getPlaylists call returns, in the server's
// order. Each playlist's Ref is its ID, which [subsonicServer.PlaylistTracks] and
// [subsonicServer.Art] take. The listing's cover art IDs are kept for Art.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Playlist]: the playlists, each with its owner, song count and length
//     when the server sends them, and how many the list holds.
//   - error: [sources.ErrBadListQuery], or the call failure.
func (s *subsonicServer) Playlists(
	ctx context.Context, query sources.ListQuery,
) (sources.Page[sources.Playlist], error) {
	err := listing.CheckListQuery(query)
	if err != nil {
		return sources.Page[sources.Playlist]{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	lists, err := s.client.Playlists(ctx)
	if err != nil {
		return sources.Page[sources.Playlist]{}, err //nolint:wrapcheck // The caller names the source.
	}

	s.keepCovers(lists)

	return sources.Page[sources.Playlist]{
		Items: listing.Convert(listing.Window(lists, query.Offset, query.Limit), s.playlist), Total: len(lists),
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
//   - []sources.Track: the playable songs as tracks.
//   - error: [subsonic.ErrNotFound] for a playlist the server does not have, or the call
//     failure.
func (s *subsonicServer) PlaylistTracks(ctx context.Context, playlist string) ([]sources.Track, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	_, songs, err := s.client.Playlist(ctx, playlist)
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller names the source.
	}

	return listing.Playable(songs, s.track), nil
}

// coverID returns the cover art ID of an album or a playlist: the one the last playlist listing
// gave the playlist whose ID is ref, or else ref itself, which getCoverArt takes for an album and,
// on Navidrome, for a playlist.
//
// Parameters:
//   - ref: the album's or the playlist's Ref.
//
// Returns:
//   - string: the cover art ID.
func (s *subsonicServer) coverID(ref string) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	if cover, ok := s.covers[ref]; ok {
		return cover
	}

	return ref
}

// keepCovers records the cover art ID of each listed playlist whose ID getCoverArt might not
// take, for [subsonicServer.coverID].
//
// Parameters:
//   - lists: the listed playlists.
func (s *subsonicServer) keepCovers(lists []subsonic.Playlist) {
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
//   - sources.Playlist: the playlist, whose Ref is its ID.
func (s *subsonicServer) playlist(list *subsonic.Playlist) sources.Playlist {
	return sources.Playlist{
		Source: s.key, Ref: list.ID, Title: list.Name, Owner: list.Owner, Count: list.SongCount,
		Duration: list.Length(),
	}
}
