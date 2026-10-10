// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// playlistsOf returns what lists a source's playlists, for a source that has them, such as
// YouTube. It is the source's browser itself, as [sources.PlaylistBrowser] asks.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - sources.PlaylistBrowser: the source's playlists.
//   - bool: whether the source lists playlists.
//
//nolint:ireturn // A source lists its playlists through the contract it implements.
func playlistsOf(src *Source) (sources.PlaylistBrowser, bool) {
	lister, ok := src.Browser.(sources.PlaylistBrowser)

	return lister, ok
}

// listsPlaylists reports whether a page of albums shows that the Albums tab lists the source's
// playlists in place of its albums: the first page of every album of a source that lists
// playlists came back empty, so the source lists no albums.
//
// Parameters:
//   - src: the active source, whose page it is.
//   - vw: the TUI state, which holds the artist filter and whether playlists show already.
//   - msg: the page, which landed in the current generation.
//
// Returns:
//   - bool: whether the Albums tab lists the playlists from now on.
func listsPlaylists(src *Source, vw *view, msg *albumPageMsg) bool {
	if vw.playlists || msg.err != nil || msg.index != 0 || len(msg.page.Items) > 0 || vw.artist.set() {
		return false
	}

	_, ok := playlistsOf(src)

	return ok
}

// showPlaylists makes the Albums tab list the active source's playlists in place of its albums,
// from the first one, and asks for the pages around the cursor. The playlists land as rows of
// the albums window, so the paging, the cursor and the grid work as they do for albums.
//
// Returns:
//   - tea.Cmd: one command per missing page.
func (m *Model) showPlaylists() tea.Cmd {
	m.view.playlists = true
	m.view.albums.reset()

	m.view.albumList = list{cursor: 0, offset: 0}
	m.view.held = ""

	return m.loadAlbums()
}

// fetchPlaylists asks a source for pages of its playlists under the current generation, which
// land as pages of albums.
//
// Parameters:
//   - src: the active source.
//   - pages: the indexes of the pages, which [window.missing] has marked in flight.
//
// Returns:
//   - tea.Cmd: one command per page, or nil when the source lists no playlists or there is no
//     page.
func (m *Model) fetchPlaylists(src *Source, pages []int) tea.Cmd {
	lister, ok := playlistsOf(src)
	if !ok {
		return nil
	}

	ctx, gen := m.lineup.generation()
	size := m.view.albums.size

	cmds := make([]tea.Cmd, 0, len(pages))
	for _, index := range pages {
		query := sources.ListQuery{Offset: index * size, Limit: size}

		cmds = append(cmds, askPlaylists(ctx, gen, lister, src.Key, index, query))
	}

	return tea.Batch(cmds...)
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
//   - tea.Cmd: the command, which delivers an albumPageMsg.
func askPlaylists(
	ctx context.Context, gen uint64, lister sources.PlaylistBrowser, key string, index int, query sources.ListQuery,
) tea.Cmd {
	return func() tea.Msg {
		page, err := lister.Playlists(ctx, query)
		if err != nil {
			err = fmt.Errorf("load playlists: %w", err)
		}

		rows := make([]sources.Album, 0, len(page.Items))
		for i := range page.Items {
			rows = append(rows, playlistAlbum(&page.Items[i]))
		}

		return albumPageMsg{
			err: err, key: key, page: sources.Page[sources.Album]{Items: rows, Total: page.Total}, index: index,
			gen: gen, playlists: true,
		}
	}
}

// playlistAlbum returns the row the Albums tab and the album detail show a playlist as: its
// title, its owner in the artist's place, and its video count and length in the album's.
//
// Parameters:
//   - playlist: the playlist.
//
// Returns:
//   - sources.Album: the row, whose Source and Ref are the playlist's.
func playlistAlbum(playlist *sources.Playlist) sources.Album {
	return sources.Album{
		Added: time.Time{}, Source: playlist.Source, Ref: playlist.Ref, Title: playlist.Title, Artist: playlist.Owner,
		Genre: "", Year: 0, Tracks: playlist.Count, Duration: playlist.Duration,
	}
}

// playlistQueue returns the queue items that play a playlist's videos, in playlist order. Each
// item names the playlist as its album by its Ref, so the playlists list marks the playlist the
// current item plays from, and the player shows the playlist's thumbnail.
//
// Parameters:
//   - tracks: the playlist's videos.
//   - ref: the Ref of the playlist.
//
// Returns:
//   - []playback.Item: one item per video.
func playlistQueue(tracks []sources.Track, ref string) []playback.Item {
	items := make([]playback.Item, 0, len(tracks))

	for i := range tracks {
		item := tracks[i].Item()

		item.AlbumRef = ref

		items = append(items, item)
	}

	return items
}

// playsFromPlaylist reports whether the current item plays from a playlist: it comes from the
// playlist's source and names the playlist as its album, as playlistQueue queues it.
//
// Parameters:
//   - item: the current item, or the zero item.
//   - playlist: the playlist's row.
//
// Returns:
//   - bool: whether the item plays from the playlist.
func playsFromPlaylist(item *playback.Item, playlist *sources.Album) bool {
	return item.AlbumRef != "" && item.Source == playlist.Source && item.AlbumRef == playlist.Ref
}

// loadPlaylist loads the videos of a playlist from its source and hands them to fn, outside the
// update loop, as loadAlbum does for an album's tracks. The outcome comes back as a tracksMsg,
// which names the playlist when its videos do not load.
//
// Parameters:
//   - src: the playlist's source.
//   - ref: the Ref of the playlist.
//   - fn: what to do with the playlist's videos.
//
// Returns:
//   - tea.Cmd: the command, or nil when the source lists no playlists.
func (m *Model) loadPlaylist(src *Source, ref string, fn albumAction) tea.Cmd {
	lister, ok := playlistsOf(src)
	if !ok {
		return nil
	}

	_, gen := m.lineup.generation()
	key, ctrl := src.Key, m.ctrl

	return m.run(func(ctx context.Context) tea.Msg {
		tracks, err := lister.PlaylistTracks(ctx, ref)
		if err != nil {
			err = fmt.Errorf("load playlist: %w", err)

			return tracksMsg{loadErr: err, playErr: nil, key: key, gen: gen, playlist: true}
		}

		items := playlistQueue(tracks, ref)

		return tracksMsg{loadErr: nil, playErr: fn(ctx, ctrl, items), key: key, gen: gen, playlist: true}
	})
}

// foundPlaylist loads the videos of a playlist a search found from the playlist's own source,
// which need not be the active one, and hands them to fn.
//
// Parameters:
//   - key: the key of the playlist's source.
//   - ref: the Ref of the playlist.
//   - fn: what to do with the playlist's videos.
//
// Returns:
//   - tea.Cmd: the command, which delivers a tracksMsg, or nil when no source has key or it
//     lists no playlists.
func (m *Model) foundPlaylist(key, ref string, fn albumAction) tea.Cmd {
	src, ok := m.lineup.byKey(key)
	if !ok {
		return nil
	}

	return m.loadPlaylist(&src, ref, fn)
}
