// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin/api"
)

// TestServerLyrics covers an item's lyrics from the server. Synced lines are moved by the
// server's offset. An item without lyrics has none, which its user data tells from an item the
// server does not have, and that one is unknown.
func TestServerLyrics(t *testing.T) {
	t.Parallel()

	server, count := connected(t, jellyfintest.Catalog{Albums: 2}, jellyfintest.CatalogToken)
	ctx := t.Context()
	words := jellyfintest.CatalogLyrics()
	offset := jellyfintest.CatalogLyricsOffset

	lyrics, err := server.Lyrics(ctx, &catalog.Track{Source: "jellyfin:2", Ref: "t1-1"})
	require.NoError(t, err)
	assert.Equal(t, catalog.Lyrics{Lines: []catalog.LyricLine{
		{Text: words[0], Start: time.Second - offset},
		{Text: words[1], Start: 4*time.Second - offset},
		{Text: words[2], Start: 9500*time.Millisecond - offset},
	}, Synced: true}, lyrics)
	assert.Zero(t, count.calls("/UserItems/t1-1/UserData"), "lyrics that came need no check")

	none, err := server.Lyrics(ctx, &catalog.Track{Source: "jellyfin:2", Ref: "t1-2"})
	require.NoError(t, err)
	assert.Equal(t, catalog.Lyrics{}, none)
	assert.Equal(t, 1, count.calls("/UserItems/t1-2/UserData"))

	_, err = server.Lyrics(ctx, &catalog.Track{Source: "jellyfin:2", Ref: "t9-1"})
	require.ErrorIs(t, err, source.ErrUnknownTrack)
}

// TestServerLyricsRefused covers lyrics from a server that refuses the credentials, which matches
// [source.ErrSignIn] and is no unknown track.
func TestServerLyricsRefused(t *testing.T) {
	t.Parallel()

	server, _ := connected(t, jellyfintest.Catalog{Albums: 1}, "wrong")

	_, err := server.Lyrics(t.Context(), &catalog.Track{Source: "jellyfin:2", Ref: "t0-1"})
	require.ErrorIs(t, err, source.ErrSignIn)
	assert.NotErrorIs(t, err, source.ErrUnknownTrack)
}

// TestItemLyrics covers turning the server's lyrics into gofi's. Lines that all say when they are
// sung are synced unless the server says they are not, a line without a start makes them plain,
// and lyrics without lines are none.
func TestItemLyrics(t *testing.T) {
	t.Parallel()

	timed := []api.LyricLine{{Start: new(int64(10000000)), Text: "one"}, {Start: new(int64(20000000)), Text: "two"}}
	plain := []catalog.LyricLine{{Text: "one", Start: 0}, {Text: "two", Start: 0}}

	tests := []struct {
		name  string
		found api.Lyrics
		want  catalog.Lyrics
	}{
		{
			name:  "synced without a say",
			found: api.Lyrics{Metadata: api.LyricMetadata{Offset: nil, IsSynced: nil}, Lyrics: timed},
			want: catalog.Lyrics{Lines: []catalog.LyricLine{
				{Text: "one", Start: time.Second}, {Text: "two", Start: 2 * time.Second},
			}, Synced: true},
		},
		{
			name:  "said not synced",
			found: api.Lyrics{Metadata: api.LyricMetadata{Offset: new(int64(5)), IsSynced: new(false)}, Lyrics: timed},
			want:  catalog.Lyrics{Lines: plain, Synced: false},
		},
		{
			name: "a line without a start",
			found: api.Lyrics{Metadata: api.LyricMetadata{Offset: nil, IsSynced: new(true)}, Lyrics: []api.LyricLine{
				timed[0], {Start: nil, Text: "two"},
			}},
			want: catalog.Lyrics{Lines: plain, Synced: false},
		},
		{name: "no lines", found: api.Lyrics{Metadata: api.LyricMetadata{}, Lyrics: nil}, want: catalog.Lyrics{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, itemLyrics(&tt.found))
		})
	}
}
