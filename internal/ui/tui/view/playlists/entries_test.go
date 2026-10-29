// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/library/availability"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestLoadEntries covers loading every entry of one of gofi's own playlists for its detail, one
// track per entry. It covers the failures: a Ref that names no playlist, and a playlist the
// library does not hold.
func TestLoadEntries(t *testing.T) {
	t.Parallel()

	lib := ownLibrary()
	late := AlbumOf(&designtest.OwnPlaylistRows()[designtest.OwnCursor])

	msg, ok := loadEntries(t.Context(), 4, lib, &late)().(tracksMsg)
	require.True(t, ok)
	require.NoError(t, msg.err)
	assert.Equal(t, uint64(4), msg.gen)
	assert.Equal(t, source.PlaylistsKey, msg.key)
	assert.Equal(t, late.Ref, msg.ref)
	require.Len(t, msg.entries, designtest.LateNightTracks)
	require.Len(t, msg.tracks, designtest.LateNightTracks)
	assert.Equal(t, library.Track(&msg.entries[3].Item), msg.tracks[3])

	bad := media.Album{Source: source.PlaylistsKey, Ref: "nope"}

	msg, ok = loadEntries(t.Context(), 4, lib, &bad)().(tracksMsg)
	require.True(t, ok)
	require.Error(t, msg.err)
	assert.Nil(t, msg.entries)

	other := media.Album{Source: source.PlaylistsKey, Ref: library.Ref(99)}

	msg, ok = loadEntries(t.Context(), 4, lib, &other)().(tracksMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, playlists.ErrNoPlaylist)
	assert.Nil(t, msg.entries)
	assert.Nil(t, msg.tracks)
}

// TestEntryOrigins covers the source each entry of a gofi playlist names. An entry names its
// source's name as the sidebar lists it, or why it cannot play: source removed or missing. It
// names nothing for an availability gofi does not know.
func TestEntryOrigins(t *testing.T) {
	t.Parallel()

	// entry builds an entry of a source with an availability.
	entry := func(key string, found availability.Availability) playlists.Entry {
		return playlists.Entry{Item: playback.Item{Source: key}, Availability: found}
	}

	origins := entryOrigins([]playlists.Entry{
		entry(source.LocalKey, availability.Available), entry(designtest.GoneServerKey, availability.SourceGone),
		entry(source.LocalKey, availability.Missing), entry(designtest.YouTubeKey, availability.Available),
	}, sourceName)

	assert.Equal(t, []string{"Local", "source removed", "missing", "YouTube"}, origins)
	assert.Empty(t, originName(availability.Availability(9), source.LocalKey, nil))
}

// TestEntryQueueFrom covers the queue items of a gofi playlist's entries that can still play.
// They start from the one at an entry or the first after it that can, or past the end when none
// can.
func TestEntryQueueFrom(t *testing.T) {
	t.Parallel()

	entries := designtest.LateNightEntries()

	items, start := (&openPlaylist{entries: entries}).queueFrom(4)
	assert.Len(t, items, designtest.LateNightTracks-2)
	assert.Equal(t, 4, start, "the entry after Glory Box plays first")
	assert.Equal(t, entries[5].Item, items[start])

	items, start = (&openPlaylist{entries: entries[4:5]}).queueFrom(0)
	assert.Empty(t, items)
	assert.Equal(t, 0, start, "no entry can play")
}
