// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestArtistsWithoutArtists covers a source that has loaded its artists and has none. The
// Artists column shows one dim row that says so, in place of a blank column. Every header
// counts its column, so the Albums and Tracks headers show 0 as the Artists one does.
func TestArtistsWithoutArtists(t *testing.T) {
	t.Parallel()

	empty := &library.ArtistsBrowser{
		Err: nil, ArtistList: nil, AlbumLists: map[string][]catalog.Album{}, TrackLists: map[string][]catalog.Track{},
		ArtistQueries: nil, AlbumQueries: nil, TrackRefs: nil, Total: 0,
	}
	s, _ := newArtistsTest(t, boardRows, empty)
	settleArtists(t, s, openActive(s))

	require.True(t, s.noArtists())

	lines := s.artistLines(0, 10)
	require.Len(t, lines, 1)
	assert.Equal(t, gapEmpty, lines[0].gap)

	pal := designtest.Palette(t)
	assert.Equal(t, []style.Segment{{Style: pal.Style(theme.TextDim, theme.Background, false), Text: emptyCopy}},
		noteOf(gapEmpty, "", pal))

	albums, albumRows := s.albumLines(0, 10)
	assert.Equal(t, "0", albums)
	assert.Empty(t, albumRows)

	tracks, trackRows := s.trackLines(0, 10, nil, &queue.Item{})
	assert.Equal(t, "0", tracks)
	assert.Empty(t, trackRows)
}

// TestArtistsEmptyCountWhileListing covers the Albums and Tracks headers while the artists still
// load or once some have loaded: they count nothing until a pick fills their column.
func TestArtistsEmptyCountWhileListing(t *testing.T) {
	t.Parallel()

	files := library.ArtistsBoard()
	s, _ := newArtistsTest(t, boardRows, files)

	assert.Empty(t, s.emptyCount(), "before the view opens")

	openActive(s)
	assert.False(t, s.noArtists(), "while the first page loads")
	assert.Empty(t, s.emptyCount())

	board, _, _ := artistsBoardState(t)
	assert.False(t, board.noArtists())
	assert.Empty(t, board.emptyCount())
}

// TestMarkLines covers the favorite's mark in each column's marker cell:
//   - in the accent, or in the selection's text on the cursor row of the column in focus.
//   - the playing marker wins on the playing track.
//   - no mark for a row not loaded or a column the view does not have.
func TestMarkLines(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)

	favs := favoriteRefs{}
	for artist := range s.Artists() {
		favs[artist.Ref] = true
	}

	for album := range s.Albums() {
		favs[album.Ref] = true
	}

	pal := designtest.Palette(t)
	st := playback.State{
		Queue: []queue.Entry{{Item: queue.ItemOf(s.tracks[5]), ID: 1}}, Current: 1, Status: playback.StatusPlaying,
	}

	cv := artistsCanvasWith(t, s, &st, favs)
	rows := strings.Split(cv.Plain(), "\n")

	assert.Contains(t, rows[3], "│*Blue Lines")
	assert.Contains(t, rows[5], "│*Mezzanine")
	assert.Contains(t, rows[8], "│▶ 6")
	mark := len([]rune(rows[5][:strings.Index(rows[5], "*Mezzanine")]))
	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, false), cv.StyleAt(mark, 5),
		"the cursor row of the column in focus marks in the selection's text")

	assert.False(t, s.favored(Pane(9), 0, favs))
	assert.False(t, s.favored(PaneTracks, len(s.tracks), favs))
	assert.Equal(t, pal.Style(theme.Accent, theme.SurfaceAlt, false), markStyle(markTrail, pal))
	assert.Equal(t, pal.Style(theme.Accent, theme.Background, false), markStyle(markPlain, pal))
}
