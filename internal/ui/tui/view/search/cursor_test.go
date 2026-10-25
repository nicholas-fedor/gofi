// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestSearchMove covers the cursor moving over rows only, across kinds and groups, skipping
// groups that show no rows, with home and end, and the selected match coming back as its own
// type for playing, adding or opening.
func TestSearchMove(t *testing.T) {
	t.Parallel()

	s := boardState(t, 0)
	navidrome := media.Results{Tracks: []media.Track{
		{Source: "navidrome:1", Ref: "tr-1", Title: "Roygbiv", Album: "Music Has the Right to Children"},
		{Source: "navidrome:1", Ref: "tr-2", Title: "Olson", Album: "Music Has the Right to Children"},
	}}
	s.answer(&answerMsg{key: "navidrome:1", answer: search.Answer{Results: navidrome}, gen: s.gen})

	artist, ok := s.FocusedArtist()
	require.True(t, ok, "the cursor starts on the first row")
	assert.Equal(t, "Boards of Canada", artist.Name)

	_, ok = s.FocusedTrack()
	assert.False(t, ok)

	s.move("down")

	album, ok := s.FocusedAlbum()
	require.True(t, ok)
	assert.Equal(t, media.Album{
		Source: "local", Ref: "Boards of Canada\x1fMusic Has the Right to Children",
		Title: "Music Has the Right to Children", Artist: "Boards of Canada", Year: 1998,
	}, album)

	for range 5 {
		s.move("j")
	}

	track, ok := s.FocusedTrack()
	require.True(t, ok, "the sixth album is not shown, so the cursor reaches the tracks")
	assert.Equal(t, "Roygbiv", track.Title)
	assert.Equal(t, "local", playback.ItemOf(track).Source)

	s.move("end")

	track, ok = s.FocusedTrack()
	require.True(t, ok)
	assert.Equal(t, "tr-2", track.Ref, "the last row is Navidrome's last track")

	s.move("k")

	track, _ = s.FocusedTrack()
	assert.Equal(t, "tr-1", track.Ref)

	s.move("home")

	_, ok = s.FocusedArtist()
	assert.True(t, ok)
}

// TestSearchNextGroup covers tab moving to the first row of the next group that shows rows,
// skipping groups with none, and wrapping from the last group to the first.
func TestSearchNextGroup(t *testing.T) {
	t.Parallel()

	s := boardState(t, 0)

	s.nextGroup()

	_, ok := s.FocusedArtist()
	assert.True(t, ok, "with one group of rows, tab stays on it")

	s.answer(&answerMsg{key: "navidrome:1", answer: search.Answer{Results: media.Results{
		Albums: []media.Album{{Source: "navidrome:1", Ref: "al-1", Title: "Geogaddi"}},
	}}, gen: s.gen})

	s.move("down")
	s.nextGroup()

	album, ok := s.FocusedAlbum()
	require.True(t, ok)
	assert.Equal(t, "al-1", album.Ref, "tab skips Jellyfin, which shows no rows")

	s.nextGroup()

	_, ok = s.FocusedArtist()
	assert.True(t, ok, "tab wraps to the first group")

	empty := newState(t, nil)
	empty.nextGroup()
	empty.move("down")

	_, ok = empty.selected()
	assert.False(t, ok, "no rows, no cursor")
}

// TestSearchCursorFollows covers the cursor staying on its match when another source's answer
// arrives and moves the rows, and falling back to the nearest earlier row of its kind when its
// row is cut from a shorter panel.
func TestSearchCursorFollows(t *testing.T) {
	t.Parallel()

	s := boardState(t, 0)

	for range 8 {
		s.move("down")
	}

	track, ok := s.FocusedTrack()
	require.True(t, ok)
	require.Equal(t, "Olson", track.Title)

	s.answer(&answerMsg{key: "navidrome:1", answer: search.Answer{
		Results: designtest.SearchResults(), Took: 41 * time.Millisecond,
	}, gen: s.gen})

	track, _ = s.FocusedTrack()
	assert.Equal(t, "Olson", track.Title, "the cursor keeps its match")

	cut := boardState(t, 0)

	for range 5 {
		cut.move("down")
	}

	album, _ := cut.FocusedAlbum()
	require.Equal(t, "Trans Canada Highway", album.Title)

	cut.Resize(15)

	album, ok = cut.FocusedAlbum()
	require.True(t, ok)
	assert.Equal(t, "Tomorrow’s Harvest", album.Title, "the nearest earlier album that still shows")
}

// TestSearchScroll covers one source's results scrolling to keep the cursor in view, a page
// moving by the panel's height, and the first row bringing back the group's header.
func TestSearchScroll(t *testing.T) {
	t.Parallel()

	s := singleState(t, 15)

	s.move("end")
	assert.Equal(t, 7, s.offset, "the last of 22 lines ends the panel")

	s.move("up")
	assert.Equal(t, 7, s.offset, "moving within the panel keeps it still")

	s.move("pgup")
	assert.Zero(t, s.offset, "the first row shows with its header")

	s.move("pgdown")
	assert.Equal(t, 6, s.offset)

	track, ok := s.FocusedTrack()
	require.True(t, ok)
	assert.Equal(t, "Track 11", track.Title, "a page down moves 14 rows")

	s.move("home")
	assert.Zero(t, s.offset)
}

// TestScrollTo covers the first line that keeps a line in view, clamped so the panel stays
// full, and the top for the first line, no line or an unknown height.
func TestScrollTo(t *testing.T) {
	t.Parallel()

	// tests lists each position and the first line it gives.
	tests := []struct {
		// name names the case.
		name string
		// offset, at, rows and total are the arguments.
		offset, at, rows, total int
		// want is the first line.
		want int
	}{
		{name: "below the panel", offset: 0, at: 20, rows: 15, total: 22, want: 6},
		{name: "inside the panel", offset: 6, at: 10, rows: 15, total: 22, want: 6},
		{name: "above the panel", offset: 6, at: 3, rows: 15, total: 22, want: 3},
		{name: "clamped to a full panel", offset: 10, at: 12, rows: 15, total: 22, want: 7},
		{name: "first line", offset: 6, at: 0, rows: 15, total: 22, want: 0},
		{name: "no line", offset: 6, at: -1, rows: 15, total: 22, want: 0},
		{name: "unknown height", offset: 6, at: 10, rows: 0, total: 22, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, scrollTo(tt.offset, tt.at, tt.rows, tt.total))
		})
	}
}
