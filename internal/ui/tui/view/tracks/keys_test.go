// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// TestTrackKeys covers the list keys moving the cursor within the listing and asking for the
// pages around it. The source keys leave the listing as it is.
func TestTrackKeys(t *testing.T) {
	t.Parallel()

	// tests lists the keys pressed in order, the cursor they leave, whether the last was handled
	// and the offsets asked for after the first page's.
	tests := []struct {
		name    string
		keys    []string
		offsets []int
		cursor  int
		handled bool
	}{
		{name: "down", keys: []string{"j", "down"}, cursor: 2, handled: true},
		{name: "up at the top", keys: []string{"k", "up"}, cursor: 0, handled: true},
		{name: "page down", keys: []string{"pgdown", "pgdown"}, cursor: 50, handled: true, offsets: []int{100}},
		{name: "page up", keys: []string{"pgdown", "pgup"}, cursor: 0, handled: true, offsets: []int{100}},
		{name: "bottom", keys: []string{"G"}, cursor: 249, handled: true, offsets: []int{100, 200}},
		{name: "top", keys: []string{"end", "g"}, cursor: 0, handled: true, offsets: []int{100, 200}},
		{name: "home", keys: []string{"G", "home"}, cursor: 0, handled: true, offsets: []int{100, 200}},
		{name: "source menu", keys: []string{keymap.SourceMenu}, cursor: 0, handled: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state, browser, _ := shownTracks(t, 250, 250)

			var handled bool

			for _, key := range tt.keys {
				var cmd tea.Cmd

				cmd, handled = press(state, key)
				landTrackPages(t, state, cmd)
			}

			assert.Equal(t, tt.handled, handled)
			assert.Equal(t, tt.cursor, state.list.Cursor())
			assert.Equal(t, append([]int{0}, tt.offsets...), browser.Offsets())
		})
	}
}

// TestTrackBottomUnknownTotal covers G on a listing whose source reports no total: the cursor
// goes to the last loaded track, and the pages after it load.
func TestTrackBottomUnknownTotal(t *testing.T) {
	t.Parallel()

	state, browser, _ := shownTracks(t, 250, media.TotalUnknown)

	cmd, handled := press(state, "G")
	require.True(t, handled)
	landTrackPages(t, state, cmd)

	assert.Equal(t, paging.DefaultPageSize-1, state.list.Cursor())
	assert.Equal(t, []int{0, 100}, browser.Offsets())
	assert.Equal(t, "200+", state.list.Count())
}

// TestTrackPlay covers enter queuing the track under the cursor and the loaded tracks after
// it, and playing the first. It queues as many as a page holds, up to the first track still
// loading.
func TestTrackPlay(t *testing.T) {
	t.Parallel()

	// tests lists the keys that place the cursor and the rows enter should queue.
	tests := []struct {
		name        string
		keys        []string
		first, last int
	}{
		{name: "to the first gap", keys: []string{"j", "j", "j"}, first: 3, last: 99},
		{name: "a page", keys: []string{"pgdown", "pgdown"}, first: 50, last: 149},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state, browser, ctrl := shownTracks(t, 250, 250)
			for _, key := range tt.keys {
				cmd, _ := press(state, key)
				landTrackPages(t, state, cmd)
			}

			items := make([]playback.Item, 0, tt.last-tt.first+1)
			for _, track := range browser.Listing[tt.first : tt.last+1] {
				items = append(items, playback.ItemOf(track))
			}

			ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once()

			cmd, handled := press(state, keymap.Enter)
			require.True(t, handled)
			require.NotNil(t, cmd)
			assert.Nil(t, cmd())
		})
	}
}

// TestTrackAdd covers a appending the track under the cursor to the queue.
func TestTrackAdd(t *testing.T) {
	t.Parallel()

	state, browser, ctrl := shownTracks(t, 250, 250)

	cmd, _ := press(state, "j")
	require.Nil(t, cmd)

	ctrl.EXPECT().Add(mock.Anything, []playback.Item{playback.ItemOf(browser.Listing[1])}).Return(nil).Once()

	cmd, handled := press(state, "a")
	require.True(t, handled)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())
}

// TestTrackCommandFails covers a refused play or add coming back as a failMsg that wraps the
// controller's error.
func TestTrackCommandFails(t *testing.T) {
	t.Parallel()

	state, _, ctrl := shownTracks(t, 250, 250)

	ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(playback.ErrClosed).Once()
	ctrl.EXPECT().Add(mock.Anything, mock.Anything).Return(playback.ErrClosed).Once()

	for _, key := range []string{keymap.Enter, "a"} {
		cmd, handled := press(state, key)
		require.True(t, handled)
		require.NotNil(t, cmd)

		msg, ok := cmd().(failMsg)
		require.True(t, ok, "%s reports its failure", key)
		require.ErrorIs(t, msg.err, playback.ErrClosed)
	}
}

// TestTrackNothingToPlay covers enter and a doing nothing while still taking the key. That
// holds on a row still loading and on a source that lists no tracks.
func TestTrackNothingToPlay(t *testing.T) {
	t.Parallel()

	loading, _, _ := newTestTracks(t, boardRows, trackSource(source.LocalKey, localName, listingTracks(t, source.LocalKey, 250, 250)))
	require.NotNil(t, openActive(loading), "the first page is in flight")

	unlisted, _, _ := newTestTracks(t, boardRows, trackSource(designtest.ServerKey, serverName, sourcemocks.NewMockBrowser(t)))
	require.Nil(t, openActive(unlisted))

	for _, view := range []*State{loading, unlisted} {
		for _, key := range []string{keymap.Enter, "a"} {
			cmd, handled := press(view, key)
			assert.True(t, handled)
			assert.Nil(t, cmd)
		}
	}
}

// TestTrackKeyFollowsSource covers a key press after the source changed without the view being
// opened again. The source keys ask the TUI for another source and leave the listing as it is.
// Enter lists the new source and asks for its first page without playing, which the player mock
// would reject.
func TestTrackKeyFollowsSource(t *testing.T) {
	t.Parallel()

	browser := listingTracks(t, source.LocalKey, 250, 250)
	other := listingTracks(t, designtest.ServerKey, 10, 10)
	state, lineup, _ := newTestTracks(t, boardRows, trackSource(source.LocalKey, localName, browser), trackSource(designtest.ServerKey, serverName, other))

	landTrackPages(t, state, openActive(state))
	require.True(t, lineup.next())

	for key, step := range map[string]int{"[": -1, "]": 1} {
		cmd, handled := press(state, key)
		require.True(t, handled)
		require.NotNil(t, cmd)
		assert.Equal(t, view.ActivateSourceMsg{Key: "", Step: step}, cmd())
	}

	assert.Equal(t, localName, state.source, "the TUI makes the other source active")

	cmd, handled := press(state, keymap.Enter)

	require.True(t, handled)
	landTrackPages(t, state, cmd)

	assert.Equal(t, serverName, state.source)
	assert.Equal(t, []int{0}, other.Offsets())
	assert.Equal(t, "Track 0", firstTrackRow(t, state))
}
