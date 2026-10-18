// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/gofi"
)

// playlistPageMsg delivers one page of a source's playlists for the Playlists view, one row per
// playlist, or why it could not be loaded.
type playlistPageMsg struct {
	// err is why the page could not be loaded, or nil.
	err error
	// key is the key of the source the page was asked of.
	key string
	// page is the page the source returned, its playlists as albums.
	page sources.Page[sources.Album]
	// index is the index of the page in the listing.
	index int
	// gen is the generation of the Playlists view the page was asked for in.
	gen uint64
}

// playlistsOf returns what lists a source's playlists, for a source that keeps them, such as a
// server or YouTube.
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
	return src.Lists, src.Lists != nil
}

// askPlaylists returns the command that asks a source for one page of its playlists for the
// Playlists view, which it delivers as a page of albums, one row per playlist.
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
//   - tea.Cmd: the command, which delivers a playlistPageMsg.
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

		return playlistPageMsg{
			err: err, key: key, page: sources.Page[sources.Album]{Items: rows, Total: page.Total}, index: index,
			gen: gen,
		}
	}
}

// playlistAlbum returns the row the Playlists view and the playlist detail show a playlist as: its
// title, its owner in the artist's place, and its track or video count and length in the album's.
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

// playlistQueue returns the queue items that play a playlist's tracks or videos, in playlist
// order. Each item keeps its own album, and names the playlist as where it is queued from, so the
// Playlists view and the playlist's detail mark the playlist and the entry the current item plays
// from. gofi's own playlists queue their entries as [playlists.Library.Entries] gives them, each
// under its own source and naming the playlist already.
//
// Parameters:
//   - tracks: the playlist's tracks.
//   - from: the playlist, as its source's key and its Ref.
//
// Returns:
//   - []playback.Item: one item per track.
func playlistQueue(tracks []sources.Track, from playback.Origin) []playback.Item {
	items := make([]playback.Item, 0, len(tracks))

	for i := range tracks {
		item := tracks[i].Item()

		item.From = from

		items = append(items, item)
	}

	return items
}

// playlistOrigin returns the origin of the items a playlist's row queues.
//
// Parameters:
//   - playlist: the playlist's row.
//
// Returns:
//   - playback.Origin: the key of the playlist's source and its Ref.
func playlistOrigin(playlist *sources.Album) playback.Origin {
	return playback.Origin{Source: playlist.Source, Ref: playlist.Ref}
}

// playsFromPlaylist reports whether the current item plays from a playlist: it names the
// playlist as where it was queued from, as playlistQueue and gofi's own playlists queue it.
//
// Parameters:
//   - item: the current item, or the zero item.
//   - playlist: the playlist's row.
//
// Returns:
//   - bool: whether the item plays from the playlist.
func playsFromPlaylist(item *playback.Item, playlist *sources.Album) bool {
	return item.From.Ref != "" && item.From == playlistOrigin(playlist)
}

// loadPlaylist loads the tracks of a playlist from its source and hands them to fn, outside the
// update loop, as loadAlbum does for an album's tracks, with the items playlistItems gives. The
// outcome comes back as a tracksMsg, which names the playlist when its tracks do not load.
//
// Parameters:
//   - src: the playlist's source.
//   - ref: the Ref of the playlist.
//   - fn: what to do with the playlist's tracks.
//
// Returns:
//   - tea.Cmd: the command, or nil when the source lists no playlists.
func (m *Model) loadPlaylist(src *Source, ref string, fn albumAction) tea.Cmd {
	lister, ok := playlistsOf(src)
	if !ok {
		return nil
	}

	_, gen := m.lineup.generation()
	key, own, ctrl := src.Key, m.ownPlaylists(src), m.ctrl

	return m.run(func(ctx context.Context) tea.Msg {
		items, err := playlistItems(ctx, lister, own, playback.Origin{Source: key, Ref: ref})
		if err != nil {
			return tracksMsg{loadErr: err, playErr: nil, key: key, gen: gen, playlist: true}
		}

		return tracksMsg{loadErr: nil, playErr: fn(ctx, ctrl, items), key: key, gen: gen, playlist: true}
	})
}

// playlistItems loads the queue items that play a playlist: the entries of one of gofi's own
// playlists that can play, as [playlists.Library.Items] gives them, or another source's tracks as
// playlistQueue queues them, without the ones the source found cannot play.
//
// Parameters:
//   - ctx: bounds the requests.
//   - lister: the playlist's source.
//   - own: gofi's own playlists when the playlist is one of them, or nil.
//   - from: the playlist, as its source's key and its Ref.
//
// Returns:
//   - []playback.Item: the items, in playlist order.
//   - error: the failure to load them.
func playlistItems(
	ctx context.Context, lister sources.PlaylistBrowser, own *playlists.Library, from playback.Origin,
) ([]playback.Item, error) {
	if own != nil && !builtIn(from.Ref) {
		id, err := gofi.ParseRef(from.Ref)
		if err != nil {
			return nil, fmt.Errorf("load playlist: %w", err)
		}

		items, _, err := own.Items(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("load playlist: %w", err)
		}

		return items, nil
	}

	tracks, err := lister.PlaylistTracks(ctx, from.Ref)
	if err != nil {
		return nil, fmt.Errorf("load playlist: %w", err)
	}

	if warmer, ok := lister.(sources.Warmer); ok {
		tracks = slices.DeleteFunc(tracks, func(track sources.Track) bool { return warmer.Unavailable(track.Ref) })
	}

	return playlistQueue(tracks, from), nil
}

// ownPlaylists returns gofi's own playlists when a source is them.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - *playlists.Library: the playlists, or nil for another source or while gofi keeps none.
func (m *Model) ownPlaylists(src *Source) *playlists.Library {
	if src.Key != sources.PlaylistsKey {
		return nil
	}

	return m.opts.Playlists
}

// foundPlaylist loads the tracks of a playlist a search found from the playlist's own source,
// which need not be the active one, and hands them to fn.
//
// Parameters:
//   - key: the key of the playlist's source.
//   - ref: the Ref of the playlist.
//   - fn: what to do with the playlist's tracks.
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
