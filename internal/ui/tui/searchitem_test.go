// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// heldSearcher is a SoundCloud source that searches as fakeSearcher does, and whose listings
// keep the board's preview and blocked tracks.
type heldSearcher struct {
	fakeSearcher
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

// TestSearchCursorSkipsHeldBack covers where the cursor starts: on the first row that plays in
// full, past a first track SoundCloud serves as a preview alone, and on the first row when no row
// plays.
func TestSearchCursorSkipsHeldBack(t *testing.T) {
	t.Parallel()

	found := sources.Results{Tracks: []sources.Track{
		{Source: boardSoundCloudKey, Ref: boardPreviewRef, Title: "Teaser"},
		{Source: boardSoundCloudKey, Ref: "soundcloud:tracks:1", Title: "Night Drive"},
	}}

	s := newSearchState(t.Context(), []search.Participant{{
		Searcher: &fakeSearcher{reply: answerWith(0, found, nil)}, Key: boardSoundCloudKey, Name: "SoundCloud",
		InSearch: true,
	}})
	s.gone = boardAvailability
	s.resize(30)
	require.NotNil(t, s.setQuery("night"))
	s.tick(searchTickMsg{gen: s.gen})
	s.answer(&searchAnswerMsg{key: boardSoundCloudKey, answer: search.Answer{Results: found}, gen: s.gen})

	track, ok := s.selectedTrack()
	require.True(t, ok)
	assert.Equal(t, "Night Drive", track.Title, "the cursor starts past the preview")

	s.gone = func(string, string) sources.Availability { return sources.Unavailable }

	track, ok = s.selectedTrack()
	require.True(t, ok)
	assert.Equal(t, "Teaser", track.Title, "with no row that plays, the cursor starts on the first")
}

// TestSearchEnterHeldBack covers enter and a on a search's track the source serves as a preview
// alone: neither plays nor queues it, as on an unavailable one, while a track that plays does.
func TestSearchEnterHeldBack(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	m := rig.model

	held := &heldSearcher{reply: answerWith(0, sources.Results{}, nil)}
	m.lineup.add(Source{Searcher: held, Key: boardSoundCloudKey, Name: "SoundCloud", Status: StatusConnected})

	assert.Equal(t, sources.PreviewOnly, m.unavailable(boardSoundCloudKey, boardPreviewRef))
	assert.Equal(t, sources.Available, m.unavailable(boardSoundCloudKey, "soundcloud:tracks:1"))
	assert.Equal(t, sources.Available, m.unavailable("nowhere:1", boardPreviewRef))

	found := sources.Results{Tracks: []sources.Track{
		{Source: boardSoundCloudKey, Ref: boardPreviewRef, Title: "Teaser"},
		{Source: boardSoundCloudKey, Ref: "soundcloud:tracks:1", Title: "Night Drive"},
	}}

	s := newSearchState(t.Context(), []search.Participant{{
		Searcher: held, Key: boardSoundCloudKey, Name: "SoundCloud", InSearch: true,
	}})
	s.gone = m.unavailable
	s.resize(30)
	require.NotNil(t, s.setQuery("t"))
	s.tick(searchTickMsg{gen: s.gen})
	s.answer(&searchAnswerMsg{key: boardSoundCloudKey, answer: search.Answer{Results: found}, gen: s.gen})

	m.view.search = s
	s.cursor = searchPick{key: boardSoundCloudKey, kind: kindTrack, index: 0}

	assert.Nil(t, m.searchEnter(), "enter on a preview plays nothing")
	assert.Nil(t, m.searchAdd(), "a on a preview queues nothing")

	s.cursor.index = 1
	assert.NotNil(t, m.searchEnter(), "enter on a track that plays plays it")
}
