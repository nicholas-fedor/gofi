// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/library/availability"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// loadEntries returns the command that loads every entry of one of gofi's own playlists for its
// detail, each with whether it can still play, as [playlists.Library.Entries] reads them.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer carries.
//   - lib: gofi's own playlists.
//   - playlist: the playlist's row.
//
// Returns:
//   - tea.Cmd: the command, which delivers a tracksMsg with the entries.
func loadEntries(ctx context.Context, gen uint64, lib Library, playlist *media.Album) tea.Cmd {
	key, ref := playlist.Source, playlist.Ref

	return func() tea.Msg {
		msg := emptyTracks(key, ref, gen)

		id, err := library.ParseRef(ref)
		if err == nil {
			var page media.Page[playlists.Entry]

			page, err = lib.Entries(ctx, id, media.ListQuery{Offset: 0, Limit: 0})
			msg.entries = page.Items
		}

		if err != nil {
			msg.err = fmt.Errorf("load playlist: %w", err)
			msg.entries = nil

			return msg
		}

		msg.tracks = make([]media.Track, 0, len(msg.entries))
		for i := range msg.entries {
			msg.tracks = append(msg.tracks, library.Track(&msg.entries[i].Item))
		}

		return msg
	}
}

// entryOrigins names the source of each entry of a gofi playlist as its detail shows it: the
// source's name as the sidebar lists it, or its kind for a source the sidebar does not list, such
// as Podcast, or why the entry cannot play, source removed or missing.
//
// Parameters:
//   - entries: the playlist's entries.
//   - name: names a source as the sidebar lists it.
//
// Returns:
//   - []string: one name per entry.
func entryOrigins(entries []playlists.Entry, name func(key string) string) []string {
	origins := make([]string, 0, len(entries))

	for i := range entries {
		origins = append(origins, originName(entries[i].Availability, entries[i].Item.Source, name))
	}

	return origins
}

// originName names where a row of gofi's own lists plays from: its source's name, or why it
// cannot play, source removed or missing.
//
// Parameters:
//   - found: whether the row can still play.
//   - source: the key of its source.
//   - name: names a source as the sidebar lists it.
//
// Returns:
//   - string: the name.
func originName(found availability.Availability, source string, name func(key string) string) string {
	switch found {
	case availability.Available:
		return name(source)
	case availability.SourceGone, availability.Missing:
		return found.String()
	default:
		return ""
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
		if entries[i].Availability != availability.Available {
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
