// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// plexPage is the most items gofi requests at a time when it reads a whole listing, such as a
// playlist's entries or every playlist.
//
// A longer listing takes several requests.
const plexPage = 500

// Playlists returns one page of the server's audio playlists, the account's own, in the query's
// order.
//
// The server sorts and pages them the newest first, by title, or the latest change first, through
// one request with the listing's total. For the most entries first gofi reads every playlist in
// pages, sorts them, and cuts the page.
//
// Each request renews the token once when the server refuses it. Each playlist's Ref is its rating
// key, which [source.PlaylistBrowser.PlaylistTracks] takes.
//
// The image the listing names, its poster, or else its composite, is kept for
// [source.ArtFetcher.Art]. Plex names no owner, so every Owner is "".
//
// Parameters:
//   - ctx: bounds each call within the API timeout.
//   - query: the page and its order, one of the four the server's playlists list in.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: the playlists, each with its entry count and length, and
//     how many the listing holds.
//   - error: [catalog.ErrBadListQuery] or [catalog.ErrUnsupportedSort] before any call, or the call
//     failure.
func (s *server) Playlists(
	ctx context.Context, query catalog.PlaylistQuery,
) (catalog.Page[catalog.Playlist], error) {
	err := catalog.CheckPlaylistQuery(query, playlistSorts())
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	if query.Sort == catalog.PlaylistTracks {
		return s.playlistsByCount(ctx, query)
	}

	listed, err := s.playlistPage(ctx, &query, query.Offset, query.Limit)
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	return catalog.Page[catalog.Playlist]{
		Items: catalog.Convert(listed.Items, s.playlist), Total: listed.Total, Skipped: 0,
	}, nil
}

// PlaylistTracks returns a playlist's tracks in playlist order, in as many requests as its length
// takes, and reads at most 100,000 entries.
//
// Each request renews the token once when the server refuses it. The entries have no streams, so
// their own metadata is looked up as an album's tracks' is, which gives each track its bit depth,
// sample rate, and gain data. Each track's Ref is its rating key, and entries without a file are
// left out.
//
// Parameters:
//   - ctx: bounds each call within the API timeout.
//   - playlist: the playlist's rating key.
//
// Returns:
//   - []catalog.Track: the playable tracks.
//   - error: an error for a ref that is not a rating key, [pms.ErrNotFound] for a
//     playlist the server does not have, or the call failure.
func (s *server) PlaylistTracks(ctx context.Context, playlist string) ([]catalog.Track, error) {
	entries, err := s.allEntries(ctx, playlist)
	if err != nil {
		return nil, err
	}

	err = s.fillStreams(ctx, entries)
	if err != nil {
		return nil, err
	}

	return catalog.Playable(entries, s.track), nil
}

// keepPlaylistArt records the image path of each listed playlist that has one, so a playlist's
// image is found by its rating key.
//
// A page with every playlist replaces the paths kept before, so a deleted playlist's path goes, and
// any other page adds to them.
//
// Parameters:
//   - listed: the page of playlists, with how many the listing holds.
//   - start: how many playlists come before the page.
func (s *server) keepPlaylistArt(listed catalog.Page[pms.Metadata], start int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if start == 0 && len(listed.Items) >= listed.Total {
		clear(s.playlistArt)
	}

	for i := range listed.Items {
		if art := listed.Items[i].Art(); art != "" {
			s.playlistArt[string(listed.Items[i].RatingKey)] = art
		}
	}
}

// playlist turns a playlist into a listed playlist.
//
// Parameters:
//   - list: the playlist.
//
// Returns:
//   - catalog.Playlist: the playlist, whose Ref is its rating key.
func (s *server) playlist(list *pms.Metadata) catalog.Playlist {
	return catalog.Playlist{
		Source: s.key, Ref: string(list.RatingKey), Title: list.Title, Owner: "", Count: list.LeafCount,
		Duration: list.Length(), Smart: list.Smart, ReadOnly: false,
	}
}

// allEntries returns every entry of a playlist, in pages of 500.
//
// Parameters:
//   - ctx: bounds each call within the API timeout.
//   - playlist: the playlist's rating key.
//
// Returns:
//   - []pms.Metadata: the entries, in playlist order.
//   - error: an error for a ref that is not a rating key, [pms.ErrNotFound], or the call failure.
func (s *server) allEntries(ctx context.Context, playlist string) ([]pms.Metadata, error) {
	entries, err := catalog.Collect(ctx, plexPage,
		func(ctx context.Context, start int) (catalog.Page[pms.Metadata], error) {
			return s.playlistEntries(ctx, playlist, start)
		})
	if err != nil {
		return nil, err
	}

	return entries, nil
}

// playlistEntries returns one page of a playlist's entries, renewing the token once when the server
// refuses it.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - playlist: the playlist's rating key.
//   - start: how many entries come before the page.
//
// Returns:
//   - catalog.Page[pms.Metadata]: the entries, and how many the playlist holds.
//   - error: an error for a ref that is not a rating key, [pms.ErrNotFound], or the call failure.
func (s *server) playlistEntries(
	ctx context.Context, playlist string, start int,
) (catalog.Page[pms.Metadata], error) {
	page, err := withRefresh(ctx, s, func(server *pms.MediaServer) (catalog.Page[pms.Metadata], error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		items, total, listErr := server.PlaylistItems(callCtx, playlist, start, plexPage)
		if listErr != nil {
			return catalog.Page[pms.Metadata]{}, fmt.Errorf("list playlist %s: %w", playlist, listErr)
		}

		return catalog.Page[pms.Metadata]{Items: items, Total: total, Skipped: 0}, nil
	})
	if err != nil {
		return catalog.Page[pms.Metadata]{}, err
	}

	return page, nil
}

// playlistPage returns one page of the server's audio playlists in an order the server sorts, and
// keeps the images it names.
//
// It renews the token once when the server refuses it.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - query: the order, one the server sorts playlists in, without its page being read.
//   - start: how many playlists come before the page.
//   - size: the most playlists the page has.
//
// Returns:
//   - catalog.Page[pms.Metadata]: the playlists, and how many the listing holds.
//   - error: the call failure.
func (s *server) playlistPage(
	ctx context.Context, query *catalog.PlaylistQuery, start, size int,
) (catalog.Page[pms.Metadata], error) {
	listed, err := withRefresh(ctx, s, func(server *pms.MediaServer) (catalog.Page[pms.Metadata], error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		items, total, listErr := server.Playlists(callCtx, query, start, size)
		if listErr != nil {
			return catalog.Page[pms.Metadata]{}, fmt.Errorf("list playlists: %w", listErr)
		}

		return catalog.Page[pms.Metadata]{Items: items, Total: total, Skipped: 0}, nil
	})
	if err != nil {
		return catalog.Page[pms.Metadata]{}, err
	}

	s.keepPlaylistArt(listed, start)

	return listed, nil
}

// playlistsByCount returns one page of every audio playlist, the most entries first.
//
// gofi sorts them from every playlist the server lists by title, read in pages of 500.
//
// Parameters:
//   - ctx: bounds the calls.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: the playlists, and how many there are.
//   - error: the call failure.
func (s *server) playlistsByCount(
	ctx context.Context, query catalog.PlaylistQuery,
) (catalog.Page[catalog.Playlist], error) {
	all, err := catalog.Collect(ctx, plexPage,
		func(ctx context.Context, start int) (catalog.Page[pms.Metadata], error) {
			byName := catalog.PlaylistQuery{Offset: 0, Limit: 0, Sort: catalog.PlaylistName, Reversed: false}

			return s.playlistPage(ctx, &byName, start, plexPage)
		})
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	s.keepPlaylistArt(catalog.Page[pms.Metadata]{Items: all, Total: len(all), Skipped: 0}, 0)

	dated := catalog.Convert(all, func(list *pms.Metadata) catalog.DatedPlaylist {
		return catalog.DatedPlaylist{Created: time.Time{}, Changed: time.Time{}, Playlist: s.playlist(list)}
	})

	sorted, err := catalog.SortPlaylists(dated, query)
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	return catalog.Page[catalog.Playlist]{
		Items: catalog.PageItems(sorted, query.Offset, query.Limit), Total: len(sorted), Skipped: 0,
	}, nil
}

// playlistImage returns the server path of the image the last playlist listing named for the
// playlist whose rating key is ref.
//
// Parameters:
//   - ref: an album's or a playlist's rating key.
//
// Returns:
//   - string: the path, for [pms.MediaServer.Image].
//   - bool: whether ref is a listed playlist with an image.
func (s *server) playlistImage(ref string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	path, ok := s.playlistArt[ref]

	return path, ok
}

// playlistSorts returns the orders a Plex server's playlists list in, the default first.
//
// The orders are the newest first, which is the default, by title, the latest change first, and the
// most entries first, which gofi sorts by itself.
//
// Returns:
//   - []catalog.PlaylistSort: the orders, in a new slice.
func playlistSorts() []catalog.PlaylistSort {
	return []catalog.PlaylistSort{
		catalog.PlaylistAdded, catalog.PlaylistName, catalog.PlaylistChanged, catalog.PlaylistTracks,
	}
}
