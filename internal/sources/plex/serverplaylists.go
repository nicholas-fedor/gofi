// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
)

// Limits of reading a playlist's entries.
const (
	// plexEntries is the most entries of a playlist one request asks for. A longer playlist takes
	// several requests.
	plexEntries = 500
	// plexPlaylistPages is the most requests one playlist's entries take, 100,000 entries, which
	// is as many as a playlist of gofi's own holds. It stops a server that keeps sending full
	// pages.
	plexPlaylistPages = 200
)

// Playlists returns one page of the server's audio playlists, the account's own, through one
// request with the listing's total, renewing the token once when the server refuses it. Each
// playlist's Ref is its rating key, which [server.PlaylistTracks] takes, and the image the
// listing names, its poster or else its composite, is kept for [server.Art]. Plex names no
// owner, so every Owner is "".
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Playlist]: the playlists, each with its entry count and length, and
//     how many the listing holds.
//   - error: [sources.ErrBadListQuery], or the call failure.
func (s *server) Playlists(
	ctx context.Context, query sources.ListQuery,
) (sources.Page[sources.Playlist], error) {
	err := listing.CheckListQuery(query)
	if err != nil {
		return sources.Page[sources.Playlist]{}, err
	}

	listed, err := WithRefresh(ctx, s, func(server *MediaServer) (sources.Page[Metadata], error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		items, total, listErr := server.Playlists(callCtx, query.Offset, query.Limit)
		if listErr != nil {
			return sources.Page[Metadata]{}, fmt.Errorf("list playlists: %w", listErr)
		}

		return sources.Page[Metadata]{Items: items, Total: total}, nil
	})
	if err != nil {
		return sources.Page[sources.Playlist]{}, err
	}

	s.keepPlaylistArt(listed.Items)

	return sources.Page[sources.Playlist]{Items: listing.Convert(listed.Items, s.playlist), Total: listed.Total}, nil
}

// PlaylistTracks returns a playlist's tracks in playlist order, in as many requests as its
// length takes, up to [plexPlaylistPages]. Each request renews the token once when the server
// refuses it. The entries carry no streams, so their own metadata is looked up as an album's
// tracks' is, which gives each track its bit depth, sample rate and gain data. Each track's Ref
// is its file's part key, and entries without a file are left out.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - playlist: the playlist's rating key.
//
// Returns:
//   - []sources.Track: the playable tracks.
//   - error: [ErrBadKey] for a ref that is not a rating key, [ErrNotFound] for a
//     playlist the server does not have, or the call failure.
func (s *server) PlaylistTracks(ctx context.Context, playlist string) ([]sources.Track, error) {
	var entries []Metadata

	for range plexPlaylistPages {
		page, err := s.playlistEntries(ctx, playlist, len(entries))
		if err != nil {
			return nil, err
		}

		entries = append(entries, page.Items...)

		if len(page.Items) < plexEntries || len(entries) >= page.Total {
			break
		}
	}

	err := s.fillStreams(ctx, entries)
	if err != nil {
		return nil, err
	}

	return listing.Playable(entries, s.track), nil
}

// keepPlaylistArt records the image path of each listed playlist that names one, for
// [server.playlistImage].
//
// Parameters:
//   - lists: the listed playlists.
func (s *server) keepPlaylistArt(lists []Metadata) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range lists {
		if art := lists[i].Art(); art != "" {
			s.playlistArt[string(lists[i].RatingKey)] = art
		}
	}
}

// playlist turns a playlist into a listed playlist.
//
// Parameters:
//   - list: the playlist.
//
// Returns:
//   - sources.Playlist: the playlist, whose Ref is its rating key.
func (s *server) playlist(list *Metadata) sources.Playlist {
	return sources.Playlist{
		Source: s.key, Ref: string(list.RatingKey), Title: list.Title, Owner: "", Count: list.LeafCount,
		Duration: list.Length(),
	}
}

// playlistEntries returns one page of a playlist's entries, renewing the token once when the
// server refuses it.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - playlist: the playlist's rating key.
//   - start: how many entries come before the page.
//
// Returns:
//   - sources.Page[Metadata]: the entries, and how many the playlist holds.
//   - error: [ErrBadKey], [ErrNotFound], or the call failure.
func (s *server) playlistEntries(
	ctx context.Context, playlist string, start int,
) (sources.Page[Metadata], error) {
	page, err := WithRefresh(ctx, s, func(server *MediaServer) (sources.Page[Metadata], error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		items, total, listErr := server.PlaylistItems(callCtx, playlist, start, plexEntries)
		if listErr != nil {
			return sources.Page[Metadata]{}, fmt.Errorf("list playlist %s: %w", playlist, listErr)
		}

		return sources.Page[Metadata]{Items: items, Total: total}, nil
	})
	if err != nil {
		return sources.Page[Metadata]{}, err
	}

	return page, nil
}

// playlistImage returns the server path of the image the last playlist listing named for the
// playlist whose rating key is ref.
//
// Parameters:
//   - ref: an album's or a playlist's rating key.
//
// Returns:
//   - string: the path, for [MediaServer.Image].
//   - bool: whether ref is a listed playlist with an image.
func (s *server) playlistImage(ref string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	path, ok := s.playlistArt[ref]

	return path, ok
}
