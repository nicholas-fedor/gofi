// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package results

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
)

// TestSearchMove covers the cursor moving over rows only, across kinds and groups, with home and
// end. It skips groups that show no rows. The selected match comes back as its own type for
// playing, adding or opening.
func TestSearchMove(t *testing.T) {
	t.Parallel()

	l := boardList(t, 0)
	navidrome := catalog.Results{Tracks: []catalog.Track{
		{Source: "subsonic:1", Ref: "tr-1", Title: "Roygbiv", Album: "Music Has the Right to Children"},
		{Source: "subsonic:1", Ref: "tr-2", Title: "Olson", Album: "Music Has the Right to Children"},
	}}
	l.Answer("subsonic:1", &search.Answer{Results: navidrome})

	artist, ok := l.FocusedArtist()
	require.True(t, ok, "the cursor starts on the first row")
	assert.Equal(t, "Boards of Canada", artist.Name)

	_, ok = l.FocusedTrack()
	assert.False(t, ok)

	l.Move("down")

	album, ok := l.FocusedAlbum()
	require.True(t, ok)
	assert.Equal(t, catalog.Album{
		Source: "local", Ref: "Boards of Canada\x1fMusic Has the Right to Children",
		Title: "Music Has the Right to Children", Artist: "Boards of Canada", Year: 1998,
	}, album)

	for range 5 {
		l.Move("j")
	}

	track, ok := l.FocusedTrack()
	require.True(t, ok, "the sixth album is not shown, so the cursor reaches the tracks")
	assert.Equal(t, "Roygbiv", track.Title)
	assert.Equal(t, "local", queue.ItemOf(track).Source)

	l.Move("end")

	track, ok = l.FocusedTrack()
	require.True(t, ok)
	assert.Equal(t, "tr-2", track.Ref, "the last row is Navidrome's last track")

	l.Move("k")

	track, _ = l.FocusedTrack()
	assert.Equal(t, "tr-1", track.Ref)

	l.Move("home")

	_, ok = l.FocusedArtist()
	assert.True(t, ok)
}

// TestSearchNextGroup covers tab moving to the first row of the next group that shows rows. Tab
// skips groups with none and wraps from the last group to the first.
func TestSearchNextGroup(t *testing.T) {
	t.Parallel()

	l := boardList(t, 0)

	l.NextGroup()

	_, ok := l.FocusedArtist()
	assert.True(t, ok, "with one group of rows, tab stays on it")

	l.Answer("subsonic:1", &search.Answer{Results: catalog.Results{
		Albums: []catalog.Album{{Source: "subsonic:1", Ref: "al-1", Title: "Geogaddi"}},
	}})

	l.Move("down")
	l.NextGroup()

	album, ok := l.FocusedAlbum()
	require.True(t, ok)
	assert.Equal(t, "al-1", album.Ref, "tab skips Jellyfin, which shows no rows")

	l.NextGroup()

	_, ok = l.FocusedArtist()
	assert.True(t, ok, "tab wraps to the first group")

	empty := New(available, drivers)
	empty.NextGroup()
	empty.Move("down")

	_, ok = empty.Selected()
	assert.False(t, ok, "no rows, no cursor")
}

// TestSearchCursorFollows covers the cursor staying on its match when another source's answer
// arrives and moves the rows, and falling back to the nearest earlier row of its kind when its
// row is cut from a shorter panel.
func TestSearchCursorFollows(t *testing.T) {
	t.Parallel()

	l := boardList(t, 0)

	for range 8 {
		l.Move("down")
	}

	track, ok := l.FocusedTrack()
	require.True(t, ok)
	require.Equal(t, "Olson", track.Title)

	l.Answer("subsonic:1", &search.Answer{
		Results: library.SearchResults(), Took: 41 * time.Millisecond,
	})

	track, _ = l.FocusedTrack()
	assert.Equal(t, "Olson", track.Title, "the cursor keeps its match")

	cut := boardList(t, 0)

	for range 5 {
		cut.Move("down")
	}

	album, _ := cut.FocusedAlbum()
	require.Equal(t, "Trans Canada Highway", album.Title)

	cut.Fit(15)

	album, ok = cut.FocusedAlbum()
	require.True(t, ok)
	assert.Equal(t, "Tomorrow’s Harvest", album.Title, "the nearest earlier album that still shows")
}

// TestSearchScroll covers one source's results scrolling to keep the cursor in view. A page moves
// by the panel's height, and the first row brings back the group's header.
func TestSearchScroll(t *testing.T) {
	t.Parallel()

	l := singleList(t, 15)

	l.Move("end")
	assert.Equal(t, 7, l.offset, "the last of 22 lines ends the panel")

	l.Move("up")
	assert.Equal(t, 7, l.offset, "moving within the panel keeps it still")

	l.Move("pgup")
	assert.Zero(t, l.offset, "the first row shows with its header")

	l.Move("pgdown")
	assert.Equal(t, 6, l.offset)

	track, ok := l.FocusedTrack()
	require.True(t, ok)
	assert.Equal(t, "Track 11", track.Title, "a page down moves 14 rows")

	l.Move("home")
	assert.Zero(t, l.offset)
}

// TestScrollTo covers the first line that keeps a line in view, clamped so the panel stays full.
// The first line, no line or an unknown height gives the top.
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
