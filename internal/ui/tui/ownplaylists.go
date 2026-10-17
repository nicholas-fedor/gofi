// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/gofi"
)

// playlistsChangedMsg reports that a command changed gofi's own playlists, such as gofi playlist
// add over the socket, so the Playlists view lists them again while it shows them.
type playlistsChangedMsg struct{}

// Copy of gofi's own playlists, which no board shows.
const (
	// ownName is what the Playlists view's source picker and source menu call gofi's own
	// playlists.
	ownName = sources.PlaylistsKey
	// sourceWidth is the width of the Source column, which holds source removed.
	sourceWidth = 14
)

// ownSource returns the source of gofi's own playlists, which the Playlists view lists first. It
// lists playlists alone, as ownLists lists them: Favorites and Recently played, while gofi keeps
// them, and the user's playlists, through [gofi.Source]. It is always there, and has no covers.
//
// Parameters:
//   - opts: gofi's own playlists, or nil for none, and the favorites and the plays.
//
// Returns:
//   - *Source: the source, or nil without playlists.
func ownSource(opts *Options) *Source {
	lib := opts.Playlists
	if lib == nil {
		return nil
	}

	lists := ownLists{own: lib, lists: gofi.NewSource(lib), favs: opts.Favorites, plays: opts.History}

	return &Source{
		Browser: nil, Lists: lists, Searcher: nil, Art: nil, Err: nil, Key: sources.PlaylistsKey, Name: ownName,
		Kind: sources.PlaylistsKey, Host: "", Sorts: nil, Status: StatusConnected, InSearch: false, PlaylistsOnly: true,
	}
}

// loadBuiltin returns the command that loads Favorites or Recently played for its detail: every
// favorite, newest first, or every play, newest first, each with whether it can still play.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer carries.
//   - lists: gofi's own lists.
//   - playlist: the list's row.
//
// Returns:
//   - tea.Cmd: the command, which delivers an albumTracksMsg with the favorites or the plays.
func loadBuiltin(ctx context.Context, gen uint64, lists ownLists, playlist *sources.Album) tea.Cmd {
	key, ref := playlist.Source, playlist.Ref

	return func() tea.Msg {
		msg := albumTracksMsg{
			err: nil, key: key, ref: ref, tracks: nil, entries: nil, favorites: nil,
			plays: heardPlays{plays: nil, found: nil}, gen: gen, playlist: true,
		}

		var err error

		if ref == favoritesRef {
			msg.favorites, err = lists.favorites(ctx)
			for i := range msg.favorites {
				msg.tracks = append(msg.tracks, favoriteTrack(&msg.favorites[i]))
			}
		} else {
			msg.plays, err = lists.recent(ctx)
			for i := range msg.plays.plays {
				msg.tracks = append(msg.tracks, playTrack(&msg.plays.plays[i]))
			}
		}

		if err != nil {
			return albumTracksMsg{
				err: err, key: key, ref: ref, tracks: nil, entries: nil, favorites: nil,
				plays: heardPlays{plays: nil, found: nil}, gen: gen, playlist: true,
			}
		}

		return msg
	}
}

// loadOwnEntries returns the command that loads every entry of one of gofi's own playlists for its
// detail, each with whether it can still play, as [playlists.Library.Entries] reads them.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer carries.
//   - lib: gofi's own playlists.
//   - playlist: the playlist's row.
//
// Returns:
//   - tea.Cmd: the command, which delivers an albumTracksMsg with the entries.
func loadOwnEntries(ctx context.Context, gen uint64, lib *playlists.Library, playlist *sources.Album) tea.Cmd {
	key, ref := playlist.Source, playlist.Ref

	return func() tea.Msg {
		msg := albumTracksMsg{
			err: nil, key: key, ref: ref, tracks: nil, entries: nil, favorites: nil,
			plays: heardPlays{plays: nil, found: nil}, gen: gen, playlist: true,
		}

		id, err := gofi.ParseRef(ref)
		if err == nil {
			var page sources.Page[playlists.Entry]

			page, err = lib.Entries(ctx, id, sources.ListQuery{Offset: 0, Limit: 0})
			msg.entries = page.Items
		}

		if err != nil {
			msg.err = fmt.Errorf("load playlist: %w", err)
			msg.entries = nil

			return msg
		}

		msg.tracks = make([]sources.Track, 0, len(msg.entries))
		for i := range msg.entries {
			msg.tracks = append(msg.tracks, entryTrack(&msg.entries[i].Item))
		}

		return msg
	}
}

// entryTrack returns the track an entry's item shows as in a gofi playlist's detail.
//
// Parameters:
//   - item: the entry's item.
//
// Returns:
//   - sources.Track: the track, under the item's own source and ref.
func entryTrack(item *playback.Item) sources.Track {
	return sources.Track{
		Source: item.Source, Ref: item.Ref, Title: item.Title, Artist: item.Artist, Album: item.Album,
		AlbumRef: item.AlbumRef, Genre: "", Format: item.Format, Gain: item.Gain, Year: item.Year, Disc: item.Disc,
		Number: item.Number, Duration: item.Duration,
	}
}

// ownQueue returns the queue items that play a gofi playlist's entries from one of them: the
// entries that can still play, in playlist order, and where the one at entry, or the first after
// it that can play, sits among them.
//
// Parameters:
//   - entries: the playlist's entries.
//   - entry: the entry to play from.
//
// Returns:
//   - []playback.Item: the items that can play.
//   - int: the index of the item to play first, len(items) when no entry from entry on can play.
func ownQueue(entries []playlists.Entry, entry int) ([]playback.Item, int) {
	items := make([]playback.Item, 0, len(entries))
	start := -1

	for i := range entries {
		if entries[i].Availability != playlists.Available {
			continue
		}

		if i >= entry && start < 0 {
			start = len(items)
		}

		items = append(items, entries[i].Item)
	}

	if start < 0 {
		start = len(items)
	}

	return items, start
}

// entryOrigins names the source of each entry of a gofi playlist as its detail shows it: the
// source's name as the sidebar lists it, or its kind for a source the sidebar does not list, such
// as Podcast, or why the entry cannot play, source removed or missing.
//
// Parameters:
//   - entries: the playlist's entries.
//   - lineup: the sources as the sidebar lists them.
//
// Returns:
//   - []string: one name per entry.
func entryOrigins(entries []playlists.Entry, lineup []menuEntry) []string {
	origins := make([]string, 0, len(entries))

	for i := range entries {
		switch entries[i].Availability {
		case playlists.Available:
			origins = append(origins, nowViewSourceName(lineup, entries[i].Item.Source))
		case playlists.SourceGone, playlists.Missing:
			origins = append(origins, entries[i].Availability.String())
		default:
			origins = append(origins, "")
		}
	}

	return origins
}

// nowViewSourceName names a source as the sidebar lists it, without its host, or by its kind for
// a source the sidebar does not list.
//
// Parameters:
//   - lineup: the sources as the sidebar lists them.
//   - key: the key of the source.
//
// Returns:
//   - string: the name.
func nowViewSourceName(lineup []menuEntry, key string) string {
	for i := range lineup {
		if lineup[i].key == key {
			return lineup[i].name
		}
	}

	return sourceLabel(key)
}

// playlistsChanged lists gofi's own playlists again after a command or the TUI changed them, or
// the favorites or the plays changed, while the Playlists view lists them: the listing keeps its
// cursor, and an open detail keeps its rows and its cursor while it loads them again, or closes
// once its playlist is gone.
//
// Returns:
//   - tea.Cmd: the commands for the listing's pages and the detail's entries, or nil while the
//     view lists another source.
func (m *Model) playlistsChanged() tea.Cmd {
	lists := m.view.lists
	if lists.key != sources.PlaylistsKey {
		return nil
	}

	pos, detail := lists.shelf.albumList, lists.shelf.detail
	src, _ := m.lineup.playlistSource(sources.PlaylistsKey)

	lists.show(&src)

	lists.shelf.albumList, lists.shelf.detail = pos, detail

	return tea.Batch(m.loadPlaylists(), m.refreshPlaylist())
}

// refreshPlaylist asks again for the rows of the open detail of one of gofi's own lists, under
// the Playlists view's generation, keeping the rows it shows until the answer lands, which keeps
// the cursor in range.
//
// Returns:
//   - tea.Cmd: the command, which delivers an albumTracksMsg, or nil while no such detail shows.
func (m *Model) refreshPlaylist() tea.Cmd {
	lists := m.view.lists
	detail := lists.shelf.detail

	src, ok := m.lineup.playlistSource(lists.key)
	if detail == nil || !ok {
		return nil
	}

	ctx, gen := lists.generation()

	detail.gen = gen

	if mine, isOwn := src.Lists.(ownLists); isOwn && builtIn(detail.album.Ref) {
		return loadBuiltin(ctx, gen, mine, &detail.album)
	}

	if own := m.ownPlaylists(&src); own != nil {
		return loadOwnEntries(ctx, gen, own, &detail.album)
	}

	return nil
}
