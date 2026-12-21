// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel_test

import (
	"context"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// newCompactModel builds an 80x24 TUI browsing the design albums of the local files.
//
// The first page has loaded. A server follows the local files as the second source. It is called
// inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig.Rig: the rig.
func newCompactModel(t *testing.T) *rig.Rig {
	t.Helper()

	files := rig.ListingBrowser(source.LocalKey, 0, library.AlbumsCount)
	files.Listing = library.BoardAlbums()

	r := rig.New(t, &rig.Config{Sources: rig.Over(files, rig.ListingBrowser("server:1", 30, 30))})
	r.Size(80, 24)

	return r
}

// TestBrowseKeys covers the tab keys switching tabs and the movement keys moving the album cursor,
// even the page keys.
//
// The end key moves the cursor to the last album of the total. A tab that lists no source leaves
// the album cursor and the source alone.
func TestBrowseKeys(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newCompactModel(t)
		page := 13 // The rows the Albums panel lists at 80x24.

		// steps lists each key with where the cursor should be after it.
		steps := []struct {
			key    string
			cursor int
		}{
			{"j", 1},
			{"down", 2},
			{"k", 1},
			{"pgdown", 1 + page},
			{"pgup", 1},
			{"G", library.AlbumsCount - 1},
			{"j", library.AlbumsCount - 1},
			{"g", 0},
			{"k", 0},
		}

		for _, step := range steps {
			r.Press(step.key)
			assert.Equal(t, step.cursor, listCursor(t, r, "Albums"), step.key)
		}

		r.Press(panelview.TabQueue.Key())
		assert.Contains(t, r.Frame(), "╭─ Queue", "the Queue tab shows")

		r.Press("j")

		assert.Nil(t, r.Pressed("]"), "the Queue tab keeps the source")

		r.Press("2")
		assert.Contains(t, r.Frame(), "╭─ Albums", "the Albums tab shows")
		assert.Equal(t, 0, listCursor(t, r, "Albums"), "other tabs leave the album cursor alone")
		assert.Contains(t, r.Frame(), "Local ▾")
	})
}

// TestShowPlaying covers the key that shows what plays:
//   - a track opens its album's detail on the Albums tab, with the cursor on the track.
//   - a station opens the Queue view because it has no album.
func TestShowPlaying(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)
		r.files.Tracks = library.DetailTracks()

		playing := queue.ItemOf(r.files.Tracks[5])
		playing.AlbumRef = "mezzanine"

		r.Send(live.StateMsg(playback.State{
			Queue: []queue.Entry{{Item: playing, ID: 1}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
		}))
		r.Press(panelview.TabQueue.Key())
		r.Press(keymap.ShowPlaying)

		require.Contains(t, r.Lines()[0], "Albums › "+playing.Album)

		row := r.favoredRow(t)
		assert.Equal(t, favorites.KindTrack, row.Kind)
		assert.Equal(t, playing.Title, row.Title)

		stream := stations.Item("FIP", "https://fip.example", "", "", 0)
		r.Send(live.StateMsg(playback.State{Queue: []queue.Entry{{Item: stream, ID: 1}}, Current: 1}))
		r.Press(keymap.ShowPlaying)

		assert.Contains(t, r.Frame(), "╭─ Queue", "the Queue view shows")
	})
}

// TestSwitchSource covers ] and [ moving between the sources and listing each from its first album,
// and the only source having nowhere to switch to.
func TestSwitchSource(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newCompactModel(t)

		r.Press("j", "]")

		assert.Contains(t, r.Frame(), "server 1 ▾")
		assert.Equal(t, 0, listCursor(t, r, "Albums"))
		assert.Contains(t, r.Frame(), "╭─ Albums 30 ", "the server lists its 30 albums")

		r.Press("[")
		assert.Contains(t, r.Frame(), "Local ▾")

		files := newCtxBrowser(rig.ListingBrowser(source.LocalKey, 5, 5))
		alone := rig.New(t, &rig.Config{Sources: rig.Over(files)})
		alone.Size(80, 24)

		asked := alone.Pressed("]")
		require.NotNil(t, asked, "] asks for the next source")
		assert.Nil(t, alone.Update(asked), "a single source has nowhere to switch to")
		assert.False(t, files.generationEnded(t), "a single source keeps its generation")
	})
}

// TestRefreshSource covers ctrl+r emptying the listing and moving the cursor to the top.
//
// It asks for the first page again in a new generation. The page asked for before the refresh is
// canceled. Its own late answer and a page from the old generation are both dropped.
func TestRefreshSource(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files := rig.ListingBrowser(source.LocalKey, 40, 40)
		cached := &ctxRefresher{ctxBrowser: newCtxBrowser(files), refreshes: 0}

		r := rig.New(t, &rig.Config{Sources: rig.Over(cached)})

		old := r.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		require.NotNil(t, old)

		col, row := r.Cell("╭─ Albums")
		r.Click(col+3, row+3+5)

		fresh := r.Update(r.Key("ctrl+r"))
		require.NotNil(t, fresh)

		assert.Equal(t, 1, cached.refreshes, "ctrl+r empties the source's cache")

		r.Run(old)
		require.ErrorIs(t, files.AlbumCtxErrs[0], context.Canceled, "the refresh canceled the old request")
		assert.True(t, cached.generationEnded(t), "ctrl+r starts a new generation")
		assert.NotContains(t, r.Frame(), "60:00", "no page from before the refresh landed")
		assert.Contains(t, r.Frame(), "loading albums from Local", "the listing waits for its first page")

		r.Run(fresh)

		assert.False(t, cached.generationEnded(t), "the refresh asks in the new generation")
		assert.Contains(t, r.Frame(), "1–13 of 40")
		assert.Equal(t, 0, listCursor(t, r, "Albums"))
		assert.Equal(t, []int{0, 0}, files.Offsets())
	})
}

// TestRefreshRetriesFailure covers ctrl+r as the retry of a listing that failed.
//
// The error row goes, and the first page is asked for again, and its success marks the source
// connected.
func TestRefreshRetriesFailure(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files, server := rig.ListingBrowser(source.LocalKey, 40, 40), rig.ListingBrowser("server:1", 30, 30)
		server.Err = errRefused

		r := rig.New(t, &rig.Config{Sources: rig.Over(files, server)})
		r.Size(80, 24)
		r.Press("]")

		require.Contains(t, r.Frame(), "load failed")

		r.Press("ctrl+s")
		mark, _ := statusMark(t, r, "server 1")
		require.Equal(t, style.GlyphFailed, mark, "the server shows offline")
		r.Press("esc")

		server.Err = nil

		r.Press("ctrl+r")

		assert.NotContains(t, r.Frame(), "load failed")
		assert.Len(t, server.Queries, 2, "the refresh asks again")

		// The menu opens on the active server, and up moves its cursor off the server's row.
		r.Press("ctrl+s", "up")
		mark, tone := statusMark(t, r, "server 1")
		assert.Equal(t, style.GlyphStatus, mark)
		assert.Equal(t, toneOf(t, theme.Success), tone, "the server shows connected")
	})
}
