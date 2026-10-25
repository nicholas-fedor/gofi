// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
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

// askPlaylists returns the command that asks a source for one page of its playlists, which it
// delivers as a page of albums, one row per playlist.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer carries.
//   - lister: the source's playlists.
//   - key: the key of the source, which the answer carries.
//   - index: the index of the page, which the answer carries.
//   - query: the page to ask for.
//
// Returns:
//   - tea.Cmd: the command, which delivers a pageMsg.
func askPlaylists(
	ctx context.Context, gen uint64, lister sources.PlaylistBrowser, key string, index int, query media.ListQuery,
) tea.Cmd {
	return func() tea.Msg {
		page, err := lister.Playlists(ctx, query)
		if err != nil {
			err = fmt.Errorf("load playlists: %w", err)
		}

		rows := make([]media.Album, 0, len(page.Items))
		for i := range page.Items {
			rows = append(rows, AlbumOf(&page.Items[i]))
		}

		return pageMsg{
			err: err, key: key, page: media.Page[media.Album]{Items: rows, Total: page.Total}, index: index,
			gen: gen,
		}
	}
}

// keepRow gives the open playlist detail the playlist's row as a new listing gives it, such as a
// gofi playlist renamed by a command, so its title and the breadcrumb follow.
func (s *State) keepRow() {
	detail := s.detail
	if detail == nil {
		return
	}

	at, ok := s.playlists.Find(func(row *media.Album) bool { return row.Ref == detail.album.Ref })
	if !ok {
		return
	}

	if row, ok := s.playlists.Row(at); ok {
		detail.album = row
	}
}
