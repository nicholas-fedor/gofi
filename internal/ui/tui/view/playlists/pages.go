// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/list"
)

// AlbumOf returns the row the Playlists view and the playlist detail show a playlist as: its
// title, its owner in the artist's place, and its track or video count and length in the album's.
//
// Parameters:
//   - playlist: the playlist.
//
// Returns:
//   - media.Album: the row, whose Source and Ref are the playlist's.
func AlbumOf(playlist *media.Playlist) media.Album {
	return media.Album{
		Added: time.Time{}, Source: playlist.Source, Ref: playlist.Ref, Title: playlist.Title, Artist: playlist.Owner,
		Genre: "", Year: 0, Tracks: playlist.Count, Duration: playlist.Duration,
	}
}

// playlistPager returns what asks a source for a page of its playlists, which it gives as a page
// of albums, one row per playlist.
//
// Parameters:
//   - lister: the source's playlists, or nil for a source that lists none.
//
// Returns:
//   - list.Pager[media.Album]: the pager, or nil for a source that lists none.
func playlistPager(lister source.PlaylistBrowser) list.Pager[media.Album] {
	if lister == nil {
		return nil
	}

	return func(ctx context.Context, offset, limit int) (media.Page[media.Album], error) {
		page, err := lister.Playlists(ctx, media.ListQuery{Offset: offset, Limit: limit})
		if err != nil {
			return media.Page[media.Album]{}, fmt.Errorf("load playlists: %w", err)
		}

		rows := make([]media.Album, 0, len(page.Items))
		for i := range page.Items {
			rows = append(rows, AlbumOf(&page.Items[i]))
		}

		return media.Page[media.Album]{Items: rows, Total: page.Total}, nil
	}
}

// keepRow gives the open playlist detail the playlist's row as a new listing gives it, such as a
// gofi playlist renamed by a command. So the detail's title and the breadcrumb follow.
func (s *State) keepRow() {
	open := s.detail
	if open == nil {
		return
	}

	at, ok := s.playlists.Find(func(row *media.Album) bool { return row.Ref == open.album.Ref })
	if !ok {
		return
	}

	if row, ok := s.playlists.Row(at); ok {
		open.album = row
	}
}
