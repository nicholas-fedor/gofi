// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/roster"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// TestUnavailableRows covers a YouTube playlist's videos its source found unavailable: their
// rows dim with unavailable in place of the channel, they never warm, and playing the playlist
// leaves them out, starting from the next video that can play, so nothing asks for them.
func TestUnavailableRows(t *testing.T) {
	t.Parallel()

	videos := designtest.LikedTracks()[:20]
	m, lister, ctrl, advance := warmModel(t, videos[1].Ref, videos[2].Ref)
	playlist, _ := m.view.lists.Opened()

	frame := render(m.width, m.height, &m.state, &m.view, &m.palette)
	rows := strings.Split(frame.Plain(), "\n")
	at := slices.IndexFunc(rows, func(row string) bool { return strings.Contains(row, "  2  Glory Box") })
	require.GreaterOrEqual(t, at, 0)
	assert.Contains(t, rows[at], table.Unavailable)

	col := len([]rune(rows[at][:strings.Index(rows[at], "Glory Box")]))
	assert.Equal(t, m.palette.Dim.FG, frame.StyleAt(col, at).FG, "the row dims")

	lister.reset()
	send(m, keyRune('j'))
	advance(warmDwell)
	assert.Nil(t, send(m, warmDueMsg{gen: m.view.warm.gen}), "an unavailable video never warms")

	kept := slices.Concat(videos[:1], videos[3:])
	items := playlistItems(kept, playback.Origin{Source: boardYouTubeKey, Ref: playlist.Ref})

	ctrl.EXPECT().Play(mock.Anything, items, 1).Return(nil).Once()

	drain(t, m, send(m, keyCode(tea.KeyEnter)))
	assert.Nil(t, send(m, keyRune('a')), "an unavailable video is not queued either")

	warmed, _ := lister.seen()
	assert.NotContains(t, warmed, videos[1].Ref)
}

// heldIf returns the availability of a track that is unavailable when held is true.
//
// Parameters:
//   - held: whether the track is held back.
//
// Returns:
//   - sources.Availability: [sources.Unavailable] or [sources.Available].
func heldIf(held bool) sources.Availability {
	if held {
		return sources.Unavailable
	}

	return sources.Available
}

// heldSearcher is a SoundCloud source that searches as [designtest.Searcher] does, and whose
// listings keep the board's preview and blocked tracks.
type heldSearcher struct {
	designtest.Searcher
}

// The searcher reports the tracks it does not play in full.
var _ sources.AvailabilityChecker = (*heldSearcher)(nil)

// Availability reports the board's preview and blocked tracks.
//
// Parameters:
//   - ref: the track.
//
// Returns:
//   - sources.Availability: as boardAvailability reports it.
func (*heldSearcher) Availability(ref string) sources.Availability {
	return boardAvailability(boardSoundCloudKey, ref)
}

// TestSearchHeldBackRows covers the SoundCloud search board's tracks that do not play in full:
// the preview and the blocked track are dim throughout, title, uploader, label and length, with
// preview only and unavailable ending at column 111 a space left of the length's column, while
// the tracks around them keep their colors.
func TestSearchHeldBackRows(t *testing.T) {
	t.Parallel()

	file := "testdata/design/search-120x36-soundcloud.txt"
	st := stateFor(file)
	vw := designView(t, file)
	pal := designtest.Palette(t)
	cv := render(120, 36, &st, &vw, pal)
	rows := strings.Split(cv.Plain(), "\n")

	dim := pal.Style(theme.TextDim, theme.Background, false)

	for _, held := range []struct {
		title, uploader, label string
		row                    int
	}{
		{title: "Massive Attack - Teardrop", uploader: "Massive Attack ", label: "preview only", row: 13},
		{title: "Teardrop (Mad Professor Mix)", uploader: "Mad Professor ", label: "unavailable", row: 17},
	} {
		title := columnOf(t, rows[held.row], held.title, 0)
		end := columnOf(t, rows[held.row], held.label, 0) + len(held.label) - 1
		assert.Equal(t, 111, end, "%s ends at column 111", held.label)

		for _, col := range []int{title, columnOf(t, rows[held.row], held.uploader, title+1), end, 116} {
			assert.Equal(t, dim, cv.StyleAt(col, held.row), "%s at column %d", held.label, col)
		}
	}

	assert.NotEqual(t, dim, cv.StyleAt(columnOf(t, rows[14], "Teardrop", 0), 14), "a track that plays keeps its colors")
}

// columnOf returns the column where text first shows on a row from column from on, failing the
// test when it does not show.
//
// Parameters:
//   - t: the test.
//   - row: the row, one rune a cell.
//   - text: the text.
//   - from: the first column to look from.
//
// Returns:
//   - int: the column.
func columnOf(t *testing.T, row, text string, from int) int {
	t.Helper()

	runes := []rune(row)

	for col := from; col < len(runes); col++ {
		if strings.HasPrefix(string(runes[col:]), text) {
			return col
		}
	}

	require.Failf(t, "text not on the row", "%q in %q", text, row)

	return 0
}

// TestSearchHeldBack covers the Search view checking the tracks a search found against what
// their source plays: a source's preview counts as held back, so the cursor starts past it, and
// a source the TUI does not list holds nothing back.
func TestSearchHeldBack(t *testing.T) {
	t.Parallel()

	m, _, _ := searchModel(t)

	found := sources.Results{Tracks: []sources.Track{
		{Source: boardSoundCloudKey, Ref: boardPreviewRef, Title: "Teaser"},
		{Source: boardSoundCloudKey, Ref: "soundcloud:tracks:1", Title: "Night Drive"},
	}}

	held := &heldSearcher{Reply: designtest.AnswerWith(0, found, nil)}
	m.lineup.add(roster.Source{Searcher: held, Key: boardSoundCloudKey, Name: "SoundCloud", Status: accounts.StatusConnected, InSearch: true})

	assert.Equal(t, sources.PreviewOnly, m.unavailable(boardSoundCloudKey, boardPreviewRef))
	assert.Equal(t, sources.Available, m.unavailable(boardSoundCloudKey, "soundcloud:tracks:1"))
	assert.Equal(t, sources.Available, m.unavailable("nowhere:1", boardPreviewRef))

	drain(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))
	searched(t, m, "t")
	send(m, keyCode(tea.KeyDown))

	assert.Equal(t, "Night Drive", focusedTitle(m.view.search), "the cursor starts past the preview")
}
