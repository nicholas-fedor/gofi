// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
)

// Library is the part of the local library the TUI browses.
type Library interface {
	// Albums returns every album, most recently added first.
	Albums(ctx context.Context) ([]library.Album, error)
	// AlbumTracks returns the tracks of one album in disc and track order.
	AlbumTracks(ctx context.Context, artist, album string) ([]library.Track, error)
}

// albumsMsg delivers the albums loaded from the library.
type albumsMsg struct {
	// err is why loading failed, or nil.
	err error
	// albums are the loaded albums.
	albums []library.Album
}

// loadAlbums returns work that loads the albums.
//
// Parameters:
//   - lib: the library to read.
//
// Returns:
//   - func: the work, which takes a [context.Context] and delivers an albumsMsg.
func loadAlbums(lib Library) func(ctx context.Context) tea.Msg {
	return func(ctx context.Context) tea.Msg {
		albums, err := lib.Albums(ctx)
		if err != nil {
			return albumsMsg{err: fmt.Errorf("load albums: %w", err), albums: nil}
		}

		return albumsMsg{err: nil, albums: albums}
	}
}

// trackItem turns a library track into a queue item for the local source.
//
// Parameters:
//   - track: the indexed track.
//
// Returns:
//   - playback.Item: the item, with the track's display metadata.
func trackItem(track *library.Track) playback.Item {
	item := local.Item(track.Path)

	item.Title = track.Title
	item.Artist = track.Artist
	item.Album = track.Album
	item.Year = track.Year
	item.Duration = track.Duration

	return item
}

// albumItems loads an album's tracks as queue items.
//
// Parameters:
//   - ctx: bounds the query.
//   - lib: the library to read.
//   - album: the album to load.
//
// Returns:
//   - []playback.Item: the album's tracks in order.
//   - error: a failure to read the library.
func albumItems(ctx context.Context, lib Library, album *library.Album) ([]playback.Item, error) {
	tracks, err := lib.AlbumTracks(ctx, album.Artist, album.Title)
	if err != nil {
		return nil, fmt.Errorf("load album: %w", err)
	}

	items := make([]playback.Item, 0, len(tracks))
	for i := range tracks {
		items = append(items, trackItem(&tracks[i]))
	}

	return items, nil
}
