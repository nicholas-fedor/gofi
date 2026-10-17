// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// TestArtistsWithoutArtists covers a source that has loaded its artists and has none: the
// Artists column shows one dim row that says so, in place of a blank column, and every header
// counts its column, the Albums and Tracks headers 0 as the Artists one does.
func TestArtistsWithoutArtists(t *testing.T) {
	t.Parallel()

	empty := &artistsBrowser{
		err: nil, artists: nil, albums: map[string][]sources.Album{}, tracks: map[string][]sources.Track{},
		artistQueries: nil, albumQueries: nil, trackRefs: nil, total: 0,
	}
	s, _ := newArtistsTest(t, artistsRows(36), empty)
	settleArtists(t, s, s.open())

	require.True(t, s.noArtists())

	lines := s.artistLines(0, 10)
	require.Len(t, lines, 1)
	assert.Equal(t, artistsGapEmpty, lines[0].gap)

	pal := gofiPalette(t)
	assert.Equal(t, []style.Segment{{Style: pal.Style(theme.TextDim, theme.Background, false), Text: artistsEmptyCopy}},
		artistsNote(artistsGapEmpty, "", pal))

	albums, albumRows := s.albumLines(0, 10)
	assert.Equal(t, "0", albums)
	assert.Empty(t, albumRows)

	tracks, trackRows := s.trackLines(0, 10, nil, &playback.Item{})
	assert.Equal(t, "0", tracks)
	assert.Empty(t, trackRows)
}

// TestArtistsEmptyCountWhileListing covers the Albums and Tracks headers while the artists still
// load or once some have loaded: they count nothing until a pick fills their column.
func TestArtistsEmptyCountWhileListing(t *testing.T) {
	t.Parallel()

	files := artistsBoardBrowser()
	s, _ := newArtistsTest(t, artistsRows(36), files)

	assert.Empty(t, s.emptyCount(), "before the view opens")

	s.open()
	assert.False(t, s.noArtists(), "while the first page loads")
	assert.Empty(t, s.emptyCount())

	board, _, _ := artistsBoardState(t)
	assert.False(t, board.noArtists())
	assert.Empty(t, board.emptyCount())
}
