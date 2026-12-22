// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/source"
	widget "github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// likedRig returns the view open on Liked Music's detail, as the playlist board shows it, with its
// 412 videos loaded and the cursor on the first.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig: the rig.
func likedRig(t *testing.T) *rig {
	t.Helper()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)
	r.openAt(t, 0)

	return r
}

// builtinRig returns the view open on the detail of one of gofi's own lists. That is Favorites at
// row 0, Recently played at row 1, or Late Night at playliststest.OwnCursor.
//
// Parameters:
//   - t: the test.
//   - row: the row of the list.
//
// Returns:
//   - *rig: the rig.
func builtinRig(t *testing.T, row int) *rig {
	t.Helper()

	r, _, _ := ownRig(t)
	r.openAt(t, row)

	return r
}

// pointDetail puts the cursor of the open detail on a row.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - row: the row, from 0.
func pointDetail(t *testing.T, r *rig, row int) {
	t.Helper()

	cmd, ok := r.s.Click(widget.RowZone{Index: row})
	require.True(t, ok)
	require.Nil(t, cmd)
}

// focusedTitle returns the title of the track under the open detail's cursor, or "" when the cursor
// is on no loaded row.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - string: the title.
func focusedTitle(r *rig) string {
	row, ok := r.s.Focused()
	if !ok {
		return ""
	}

	return row.Track.Title
}

// drawnDetail draws the view in a canvas the size of the full layout's main panel and returns its
// text.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - string: the text.
func drawnDetail(t *testing.T, r *rig) string {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(fullWidth, fullHeight, pal.Base)
	frame := view.Frame{
		Playback: new(playliststest.YouTubePlayback()), Marks: favoriteRefs{}, Control: nil, Covers: noCovers{},
	}

	r.s.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: fullWidth, Height: fullHeight}, &frame, pal)

	return cv.Plain()
}

// TestOpenDetail covers enter on a playlist, which opens its detail fitted to the panel.
//
// It asks the playlist's source for the playlist's own tracks, not an album's, under the view's
// generation. The tracks land and set the source's status under the lineup's generation.
func TestOpenDetail(t *testing.T) {
	t.Parallel()

	lister := youtubeLister()
	r := newRig(t, nil, youtubeSource(lister))

	assert.Nil(t, r.s.openDetail(), "the cursor is on no loaded playlist")

	r.open(t)
	r.openAt(t, 0)

	_, gen := r.s.generation()
	drawn := drawnDetail(t, r)

	assert.Equal(t, []string{playliststest.LikedRef}, lister.Asked)
	assert.Contains(t, drawn, "1–15 of 412", "the detail fits the panel")
	assert.NotContains(t, drawn, "Source", "a YouTube playlist's videos all play from YouTube")
	assert.Len(t, r.s.detail.Tracks(), playliststest.LikedVideos)
	assert.Equal(t, report{err: nil, key: accounts.YouTubeKey, gen: lineupGen}, r.lineup.reports[1])

	r.s.Update(detail.TracksMsg{
		Key: accounts.YouTubeKey, Ref: playliststest.LikedRef, Tracks: playliststest.LikedTracks()[:1], Gen: gen,
	})
	assert.Len(t, r.s.detail.Tracks(), 1, "the detail asked under the view's generation")
}

// TestStaleDetailTracks covers tracks that no longer belong to the open detail.
//
// An answer from an older generation, for another playlist, or of another source is dropped without
// a status. With no detail open, every answer is dropped.
func TestStaleDetailTracks(t *testing.T) {
	t.Parallel()

	r := likedRig(t)
	_, gen := r.s.generation()
	reports := len(r.lineup.reports)

	for _, msg := range []detail.TracksMsg{
		{Key: accounts.YouTubeKey, Ref: playliststest.LikedRef, Gen: gen - 1},
		{Key: accounts.YouTubeKey, Ref: "PLboard07", Gen: gen},
		{Key: designtest.ServerKey, Ref: playliststest.LikedRef, Gen: gen},
	} {
		cmd, ok := r.s.Update(msg)
		assert.True(t, ok)
		assert.Nil(t, cmd)
	}

	assert.Len(t, r.s.detail.Tracks(), playliststest.LikedVideos, "the stale answers are dropped")
	assert.Len(t, r.lineup.reports, reports)

	r.s.close()
	r.s.landDetail(&detail.TracksMsg{Key: accounts.YouTubeKey, Ref: playliststest.LikedRef, Gen: gen})
	assert.Len(t, r.lineup.reports, reports)
}

// TestDetailFails covers tracks that do not load, whose failure sets the source's status and leaves
// the detail open with no tracks and the failed row.
func TestDetailFails(t *testing.T) {
	t.Parallel()

	lister := youtubeLister()
	r := newRig(t, nil, youtubeSource(lister))
	r.open(t)

	lister.Err = errRefused
	r.s.playlists.Point(0)
	settle(t, r.s, r.s.openDetail())

	require.True(t, r.s.detailed())
	assert.False(t, r.s.loaded())
	assert.Empty(t, r.s.detail.Tracks())
	assert.Contains(t, drawnDetail(t, r), style.GlyphFailed+table.FailedCopy, "the detail shows the failed row")
	require.ErrorIs(t, r.lineup.reports[len(r.lineup.reports)-1].err, errRefused)
}

// TestReloadDetail covers loading the open detail's tracks again. A load needs an open detail and a
// listed source. It drops the rows until the answer arrives.
func TestReloadDetail(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)

	assert.Nil(t, r.s.askDetail((*detail.Detail).Reload), "no open shows")

	r.openAt(t, 0)

	cmd := r.s.askDetail((*detail.Detail).Reload)
	require.NotNil(t, cmd)
	assert.False(t, r.s.loaded(), "the open shows its loading row")

	settle(t, r.s, cmd)
	assert.True(t, r.s.loaded())

	r.listed = nil
	assert.Nil(t, r.s.askDetail((*detail.Detail).Reload))
	assert.Nil(t, r.s.askDetail((*detail.Detail).Refresh))
}

// TestRefreshDetail covers asking again for the rows of a detail of gofi's own lists, which keeps
// the rows it shows until the answer arrives, while another source's playlist asks for nothing.
func TestRefreshDetail(t *testing.T) {
	t.Parallel()

	assert.Nil(t, likedRig(t).s.askDetail((*detail.Detail).Refresh), "a YouTube playlist keeps its videos")

	r := newRig(t, nil)
	assert.Nil(t, r.s.askDetail((*detail.Detail).Refresh), "no open shows")

	for _, row := range []int{0, playliststest.OwnCursor} {
		r = builtinRig(t, row)
		pointDetail(t, r, 3)

		title := focusedTitle(r)

		cmd := r.s.askDetail((*detail.Detail).Refresh)
		require.NotNil(t, cmd)
		assert.True(t, r.s.loaded(), "the rows stay until the answer lands")

		settle(t, r.s, cmd)
		assert.Equal(t, title, focusedTitle(r), "the detail keeps its cursor")
		assert.Equal(t, r.s.detail.Tracks()[3].Title, focusedTitle(r))
	}
}

// TestDeletedPlaylist covers the detail of one of gofi's own playlists that a command deleted,
// which closes without a status.
func TestDeletedPlaylist(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, playliststest.OwnCursor)
	reports := len(r.lineup.reports)
	_, gen := r.s.generation()

	r.s.landDetail(&detail.TracksMsg{
		Err: playlists.ErrNoPlaylist, Key: source.PlaylistsKey, Ref: library.Ref(playliststest.LateNightID), Gen: gen,
	})

	assert.False(t, r.s.detailed())
	assert.Len(t, r.lineup.reports, reports)
}

// TestRows covers where a source keeps the rows of its playlist details. For gofi's own lists, that
// is gofi's built-in lists and its own playlists, and for another source, its playlists alone.
func TestRows(t *testing.T) {
	t.Parallel()

	lister, lib := ownLister(), ownLibrary()
	r := newRig(t, lib, ownSource(lister))
	own := ownSource(lister)

	assert.Equal(t, &detail.Rows{Builtins: lister, Own: lib, Lists: lister}, r.s.rows(&own))

	youtube := youtubeSource(youtubeLister())
	rows := r.s.rows(&youtube)

	assert.Nil(t, rows.Builtins)
	assert.Nil(t, rows.Own)
	assert.Equal(t, youtube.Lists, rows.Lists)
}
