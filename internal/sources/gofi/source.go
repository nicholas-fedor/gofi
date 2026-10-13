// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package gofi

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playlists"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// Source lists gofi's own playlists.
type Source struct {
	// lib keeps the playlists.
	lib *playlists.Library
}

// Names of the source.
const (
	// Name is the key the source registers under, which no account may take.
	Name = playlists.SourceName
	// Owner is the owner of every playlist the source lists.
	Owner = "gofi"
)

var (
	// ErrNotPlayable is returned by [Source.Open], since every entry plays under its own source.
	ErrNotPlayable = errors.New("gofi playlist entries play under their own source")
	// ErrBadRef is returned for a ref that is no playlist's.
	ErrBadRef = errors.New("not a playlist reference")
)

var (
	_ sources.Source          = (*Source)(nil)
	_ sources.PlaylistBrowser = (*Source)(nil)
)

// NewSource returns the source of the playlists lib keeps.
//
// Parameters:
//   - lib: the playlists.
//
// Returns:
//   - *Source: the source.
func NewSource(lib *playlists.Library) *Source {
	return &Source{lib: lib}
}

// Open refuses, since no queue item names the source: every entry plays under its own source.
//
// Parameters:
//   - _: the context, which Open does not need.
//   - ref: the ref asked for.
//
// Returns:
//   - *sources.Stream: always nil.
//   - error: [ErrNotPlayable].
func (*Source) Open(_ context.Context, ref string) (*sources.Stream, error) {
	return nil, fmt.Errorf("open %q: %w", ref, ErrNotPlayable)
}

// PlaylistTracks returns the tracks of the playlist whose ref is playlist, in playlist order,
// each under its own source and ref. Entries that can no longer play are left out.
//
// Parameters:
//   - ctx: bounds the query and the check.
//   - playlist: the playlist's ref.
//
// Returns:
//   - []sources.Track: the tracks.
//   - error: [ErrBadRef], [playlists.ErrNoPlaylist], or the query failure.
func (s *Source) PlaylistTracks(ctx context.Context, playlist string) ([]sources.Track, error) {
	id, err := ParseRef(playlist)
	if err != nil {
		return nil, err
	}

	items, _, err := s.lib.Items(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list playlist: %w", err)
	}

	tracks := make([]sources.Track, 0, len(items))
	for i := range items {
		tracks = append(tracks, trackOf(&items[i]))
	}

	return tracks, nil
}

// Playlists returns one page of the playlists, by name without case, each owned by gofi with its
// count and length from its entries.
//
// Parameters:
//   - ctx: bounds the query.
//   - query: the page to return. A limit of 0 or less returns every playlist from the offset.
//
// Returns:
//   - sources.Page[sources.Playlist]: the playlists, with the count of every playlist as the
//     total.
//   - error: the query failure.
func (s *Source) Playlists(ctx context.Context, query sources.ListQuery) (sources.Page[sources.Playlist], error) {
	all, err := s.lib.List(ctx)
	if err != nil {
		return sources.Page[sources.Playlist]{}, fmt.Errorf("list playlists: %w", err)
	}

	start := min(max(query.Offset, 0), len(all))
	end := len(all)

	if query.Limit > 0 {
		end = min(start+query.Limit, end)
	}

	page := make([]sources.Playlist, 0, end-start)
	for i := start; i < end; i++ {
		page = append(page, playlistOf(&all[i]))
	}

	return sources.Page[sources.Playlist]{Items: page, Total: len(all)}, nil
}

// ParseRef reads the ID in a playlist's ref.
//
// Parameters:
//   - ref: the ref.
//
// Returns:
//   - int64: the playlist's ID, for [playlists.Library.Entries] and [playlists.Library.Items].
//   - error: [ErrBadRef].
func ParseRef(ref string) (int64, error) {
	id, err := strconv.ParseInt(ref, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%w: %q", ErrBadRef, ref)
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
//   - sources.Playlist: the listing.
func playlistOf(playlist *playlists.Playlist) sources.Playlist {
	return sources.Playlist{
		Source: Name, Ref: Ref(playlist.ID), Title: playlist.Name, Owner: Owner, Count: playlist.Count,
		Duration: playlist.Duration,
	}
}

// trackOf lists an entry's item as a track of its own source.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - sources.Track: the track.
func trackOf(item *playback.Item) sources.Track {
	return sources.Track{
		Source: item.Source, Ref: item.Ref, Title: item.Title, Artist: item.Artist, Album: item.Album,
		AlbumRef: item.AlbumRef, Genre: "", Format: item.Format, Gain: item.Gain, Year: item.Year, Disc: item.Disc,
		Number: item.Number, Duration: item.Duration,
	}
}
