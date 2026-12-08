// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// ownPlaylists lists the user's playlists, which gofi keeps.
type ownPlaylists struct {
	// lib keeps the playlists.
	lib *playlists.Library
}

// Owner is the owner of every playlist the source lists.
const Owner = "gofi"

// errBadRef is returned for a ref that is no playlist's.
var errBadRef = errors.New("not a playlist reference")

// The user's playlists are a source's playlists.
var _ source.PlaylistBrowser = (*ownPlaylists)(nil)

// newOwnPlaylists returns the lister of the playlists lib keeps.
//
// Parameters:
//   - lib: the playlists.
//
// Returns:
//   - *Source: the source.
func newOwnPlaylists(lib *playlists.Library) *ownPlaylists {
	return &ownPlaylists{lib: lib}
}

// PlaylistTracks returns the tracks of the playlist whose ref is playlist, in playlist order,
// each under its own source and ref. Entries that cannot play anymore are left out.
//
// Parameters:
//   - ctx: bounds the query and the check.
//   - playlist: the playlist's ref.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: a refusal of a ref that is no playlist's, [playlists.ErrNoPlaylist], or the query failure.
func (s *ownPlaylists) PlaylistTracks(ctx context.Context, playlist string) ([]catalog.Track, error) {
	id, err := ParseRef(playlist)
	if err != nil {
		return nil, err
	}

	items, _, err := s.lib.Items(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list playlist: %w", err)
	}

	tracks := make([]catalog.Track, 0, len(items))
	for i := range items {
		tracks = append(tracks, Track(&items[i]))
	}

	return tracks, nil
}

// Playlists returns one page of the playlists, in the order the query names, either way.
//
// Each is owned by gofi, with its count and length from its entries.
//
// Parameters:
//   - ctx: bounds the query.
//   - query: the page to return and its order, one of [playlists.Sorts]. A limit of 0 or less
//     returns every playlist from the offset.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: the playlists, with the count of every playlist as the
//     total.
//   - error: [catalog.ErrUnsupportedSort] for an order gofi does not offer, or the query failure.
func (s *ownPlaylists) Playlists(
	ctx context.Context, query catalog.PlaylistQuery,
) (catalog.Page[catalog.Playlist], error) {
	listed, err := s.lib.List(ctx, query.Sort)
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, fmt.Errorf("list playlists: %w", err)
	}

	// The library's order run the other way is its listing turned around, ties included.
	if query.Reversed {
		slices.Reverse(listed)
	}

	all := catalog.Convert(listed, playlistOf)

	start := min(max(query.Offset, 0), len(all))
	end := len(all)

	if query.Limit > 0 {
		end = min(start+query.Limit, end)
	}

	return catalog.Page[catalog.Playlist]{Items: all[start:end], Total: len(all)}, nil
}

// ParseRef reads the ID in a playlist's ref.
//
// Parameters:
//   - ref: the ref.
//
// Returns:
//   - int64: the playlist's ID, for [playlists.Library.Entries] and [playlists.Library.Items].
//   - error: a refusal of a ref that is no playlist's.
func ParseRef(ref string) (int64, error) {
	id, err := strconv.ParseInt(ref, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%w: %q", errBadRef, ref)
	}

	return id, nil
}

// Ref returns the ref of a playlist: its ID in decimal.
//
// Parameters:
//   - id: the playlist's ID.
//
// Returns:
//   - string: the ref.
func Ref(id int64) string {
	return strconv.FormatInt(id, 10)
}

// playlistOf lists a playlist as a source's playlist.
//
// Parameters:
//   - playlist: the playlist.
//
// Returns:
//   - catalog.Playlist: the listing.
func playlistOf(playlist *playlists.Playlist) catalog.Playlist {
	return catalog.Playlist{
		Source: source.PlaylistsKey, Ref: Ref(playlist.ID), Title: playlist.Name, Owner: Owner, Count: playlist.Count,
		Duration: playlist.Duration,
		Smart:    false, ReadOnly: false,
	}
}

// Track lists an entry's item as a track of its own source, as a playlist's detail shows it.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - catalog.Track: the track.
func Track(item *queue.Item) catalog.Track {
	return catalog.Track{
		Source: item.Source, Ref: item.Ref, Title: item.Title, Artist: item.Artist, ArtistRef: item.ArtistRef,
		Album: item.Album, AlbumRef: item.AlbumRef, Genre: "", Format: item.Format, Gain: item.Gain, Year: item.Year,
		Disc: item.Disc, Number: item.Number, Duration: item.Duration,
	}
}
