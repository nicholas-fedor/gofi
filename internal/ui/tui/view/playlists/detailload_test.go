// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/gofi"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestOpenDetail covers enter on a playlist, which opens its detail fitted to the panel and asks
// its source for the playlist's own tracks, not an album's, under the view's generation, and the
// tracks landing, which set the source's status under the source set's generation.
func TestOpenDetail(t *testing.T) {
	t.Parallel()

	lister := youtubeLister()
	r := newRig(t, nil, youtubeSource(lister))

	assert.Nil(t, r.s.openDetail(), "the cursor is on no loaded playlist")

	r.open(t)
	r.openAt(t, 0)

	_, gen := r.s.generation()
	detail := r.s.detail

	assert.Equal(t, []string{designtest.LikedRef}, lister.Asked)
	assert.Equal(t, gen, detail.list.Gen)
	assert.Equal(t, 15, detail.list.Rows)
	assert.Len(t, detail.list.Tracks, designtest.LikedVideos)
	assert.Nil(t, detail.origins, "a YouTube playlist's videos all play from YouTube")
	assert.Equal(t, report{err: nil, key: designtest.YouTubeKey, gen: lineupGen}, r.lineup.reports[1])
}

// TestBuiltinDetails covers the details of gofi's own lists: Favorites and Recently played load
// their rows from the source's built-in lists, Late Night its entries from gofi's own playlists,
// and each row names its source as the sidebar does, or why it cannot play.
func TestBuiltinDetails(t *testing.T) {
	t.Parallel()

	favs := builtinRig(t, 0).s.detail
	assert.Len(t, favs.favorites, len(designtest.BoardFavorites()))
	assert.Equal(t, []string{"Local", "Local", "YouTube", "Internet radio", "Navidrome", "source removed"},
		favs.origins[:6])

	recent := builtinRig(t, 1).s.detail
	assert.Len(t, recent.plays.Plays, designtest.PlayCount)
	assert.Equal(t, "Internet radio", recent.origins[2])
	assert.Equal(t, "source removed", recent.origins[12])

	late := builtinRig(t, designtest.OwnCursor).s.detail
	require.Len(t, late.entries, designtest.LateNightTracks)
	assert.Equal(t, []string{"YouTube", "Navidrome", "YouTube", "Local", "source removed"}, late.origins[:5])
	assert.Equal(t, late.entries[0].Item.Title, late.list.Tracks[0].Title)
}

// TestStaleDetailTracks covers tracks that no longer belong to the open detail: an answer from an
// older generation, for another playlist or of another source is dropped without a status, and
// with no detail open every answer is dropped.
func TestStaleDetailTracks(t *testing.T) {
	t.Parallel()

	r := likedRig(t)
	_, gen := r.s.generation()
	reports := len(r.lineup.reports)

	for _, msg := range []tracksMsg{
		emptyTracks(designtest.YouTubeKey, designtest.LikedRef, gen-1),
		emptyTracks(designtest.YouTubeKey, "PLboard07", gen),
		emptyTracks(designtest.ServerKey, designtest.LikedRef, gen),
	} {
		cmd, ok := r.s.Update(msg)
		assert.True(t, ok)
		assert.Nil(t, cmd)
	}

	assert.Len(t, r.s.detail.list.Tracks, designtest.LikedVideos, "the stale answers are dropped")
	assert.Len(t, r.lineup.reports, reports)

	r.s.Close()
	r.s.landDetail(new(emptyTracks(designtest.YouTubeKey, designtest.LikedRef, gen)))
	assert.Len(t, r.lineup.reports, reports)
}

// TestDetailFails covers tracks that do not load, whose failure sets the source's status and
// leaves the detail open with no tracks.
func TestDetailFails(t *testing.T) {
	t.Parallel()

	lister := youtubeLister()
	r := newRig(t, nil, youtubeSource(lister))
	r.open(t)

	lister.Err = errRefused
	r.s.list.Cursor = 0
	settle(t, r.s, r.s.openDetail())

	require.True(t, r.s.Detailed())
	assert.False(t, r.s.Loaded())
	require.ErrorIs(t, r.s.detail.list.Err, errRefused)
	require.ErrorIs(t, r.lineup.reports[len(r.lineup.reports)-1].err, errRefused)
}

// TestReloadDetail covers loading the open detail's tracks again: nothing while no detail shows
// or once the view's source is gone, and the rows dropped until the answer lands.
func TestReloadDetail(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)

	assert.Nil(t, r.s.reloadDetail(), "no detail shows")

	r.openAt(t, 0)

	cmd := r.s.reloadDetail()
	require.NotNil(t, cmd)
	assert.False(t, r.s.Loaded(), "the detail shows its loading row")

	settle(t, r.s, cmd)
	assert.True(t, r.s.Loaded())

	r.listed = nil
	assert.Nil(t, r.s.reloadDetail())
	assert.Nil(t, r.s.refreshDetail())
}

// TestRefreshDetail covers asking again for the rows of a detail of gofi's own lists, which
// keeps the rows it shows until the answer lands, and nothing for another source's playlist.
func TestRefreshDetail(t *testing.T) {
	t.Parallel()

	assert.Nil(t, likedRig(t).s.refreshDetail(), "a YouTube playlist keeps its videos")

	r := newRig(t, nil)
	assert.Nil(t, r.s.refreshDetail(), "no detail shows")

	for _, row := range []int{0, designtest.OwnCursor} {
		r = builtinRig(t, row)
		r.s.detail.list.Pos.Cursor = 3

		cmd := r.s.refreshDetail()
		require.NotNil(t, cmd)
		assert.True(t, r.s.Loaded(), "the rows stay until the answer lands")

		settle(t, r.s, cmd)
		assert.Equal(t, 3, r.s.detail.list.Pos.Cursor)
	}
}

// TestDeletedPlaylist covers the detail of one of gofi's own playlists that a command deleted,
// which closes without a status.
func TestDeletedPlaylist(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, designtest.OwnCursor)
	reports := len(r.lineup.reports)
	_, gen := r.s.generation()

	msg := emptyTracks(sources.PlaylistsKey, gofi.Ref(designtest.LateNightID), gen)
	msg.err = playlists.ErrNoPlaylist

	r.s.landDetail(&msg)

	assert.False(t, r.s.Detailed())
	assert.Len(t, r.lineup.reports, reports)
}
