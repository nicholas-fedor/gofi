// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel_test

import (
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// boardServerName is the display name of the Navidrome server the boards list.
const boardServerName = "Navidrome"

// fullTestModel builds a 120x36 TUI over no sources that shows the Queue board's queue.
//
// It draws in the dark appearance. It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig.Rig: the rig.
func fullTestModel(t *testing.T) *rig.Rig {
	t.Helper()

	r := rig.New(t, &rig.Config{Sources: []source.Connection{}})
	r.Size(37, 12)
	r.Send(live.StateMsg(designtest.State()))
	r.Size(120, 36)
	r.Send(live.StateMsg(designtest.QueueState()))

	return r
}

// closeSearch presses esc until the Search view closes, at most three times.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
func closeSearch(t *testing.T, r *rig.Rig) {
	t.Helper()

	for range 3 {
		if !strings.Contains(r.Lines()[0], "gofi › Search") {
			return
		}

		r.Press("esc")
	}

	require.NotContains(t, r.Lines()[0], "gofi › Search", "esc closes the Search view")
}

// TestQueueViewKeys covers the Queue view in the TUI.
//
// 5 opens it with the cursor on the playing entry. Its keys drive the controller with that entry.
// The playback keys keep their meaning there. The list pages by the rows the panel shows.
func TestQueueViewKeys(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := fullTestModel(t)
		st := designtest.QueueState()
		playing := st.Queue[designtest.QueuePlaying].ID

		mock.InOrder(
			r.Ctrl.EXPECT().Move(mock.Anything, playing, 1).Return(nil).Once(),
			r.Ctrl.EXPECT().Move(mock.Anything, playing, -1).Return(nil).Once(),
			r.Ctrl.EXPECT().Clear(mock.Anything).Return(nil).Once(),
			r.Ctrl.EXPECT().Reshuffle(mock.Anything).Return(nil).Once(),
			r.Ctrl.EXPECT().Remove(mock.Anything, playing).Return(nil).Once(),
			r.Ctrl.EXPECT().Jump(mock.Anything, playing).Return(nil).Once(),
			r.Ctrl.EXPECT().Next(mock.Anything).Return(nil).Once(),
		)

		r.Update(r.Key(panelview.TabQueue.Key()))

		assert.Contains(t, r.Frame(), "╭─ Queue 18 tracks", "the Queue panel shows")
		assert.Contains(t, cursorText(t, r, "Queue"), st.Queue[designtest.QueuePlaying].Item.Title)

		for _, key := range []string{"J", "K", "c", "S", "x", "enter", "n"} {
			assert.Nil(t, r.Pressed(key), key)
		}

		// At 80x24 a page is shorter than the queue. So a page up from the last entry lands on the
		// entry as many places up as the panel shows rows below its header, and on no other.
		r.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

		rows := layout.PanelHeight(24) - style.BorderCells - table.HeaderRows
		last := len(st.Queue) - 1
		require.Less(t, rows, last, "a page is shorter than the queue")

		r.Update(r.Key("end"))
		r.Update(r.Key("pgup"))

		assert.Contains(t, cursorText(t, r, "Queue"), st.Queue[last-rows].Item.Title)
	})
}

// radioModel builds a 120x36 TUI over no sources that keeps one station.
//
// Its Radio view lists the stations of its session with no station editor. It is called inside a
// synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig.Rig: the rig.
func radioModel(t *testing.T) *rig.Rig {
	t.Helper()

	r := rig.New(t, &rig.Config{
		Sources: []source.Connection{},
		Options: func(opts *tui.Options) { opts.Radio.Stations = nil },
	})

	_, err := stations.NewLibrary(r.Session.Store).AddStation(t.Context(), "FIP", "https://fip.example/stream.mp3", stations.Details{})
	require.NoError(t, err)

	r.Size(120, 36)

	return r
}

// TestRadioViewInModel covers the Radio view in the TUI.
//
// 6 loads the stations the first time it opens. n, e and i ask for their dialogs rather than reach
// the playback keys there. ctrl+r lists the stations again. Enter plays the station under the
// cursor. A snapshot of it streaming shows the NOW STREAMING block.
func TestRadioViewInModel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := radioModel(t)
		station := queue.Item{
			Source: source.RadioKey, Ref: "https://fip.example/stream.mp3", Title: "FIP", Artist: "", Album: "",
			Format: audio.Format{}, Year: 0, Duration: 0,
		}

		r.Ctrl.EXPECT().Play(mock.Anything, []queue.Item{station}, 0).Return(nil).Once()

		r.Press(panelview.TabRadio.Key())
		assert.Contains(t, r.Frame(), "Radio 1 station")

		for _, key := range []string{"n", "e", "i"} {
			before := r.Frame()

			asked := r.Pressed(key)
			require.NotNil(t, asked, "the view asks for its dialog with %s", key)

			assert.Nil(t, r.Update(asked), key)
			assert.Equal(t, before, r.Frame(), "a TUI without a station editor opens no dialog")
		}

		_, err := stations.NewLibrary(r.Session.Store).AddStation(t.Context(), "KEXP 90.3", "https://kexp.example/stream", stations.Details{})
		require.NoError(t, err)

		r.Press("ctrl+r")
		assert.Contains(t, r.Frame(), "Radio 2 stations")

		assert.Nil(t, r.Pressed("enter"))

		r.Send(live.StateMsg(playback.State{
			Queue: []queue.Entry{{Item: station, ID: 1}}, Current: 1, StreamTitle: "Le jazz", Volume: 1,
			Status: playback.StatusPlaying,
		}))
		assert.Contains(t, r.Frame(), "NOW STREAMING")

		r.Press("2", panelview.TabRadio.Key())
		assert.Contains(t, r.Frame(), "Radio 2 stations", "the stations stay loaded")
	})
}

// sourcesModel builds a 120x36 TUI over the local files and one server.
//
// Its Sources view changes them through a fake admin. The local files search through a searcher
// that finds nothing, so the Search view shows which sources it asks. It is called inside a
// synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig.Rig: the rig.
//   - *accountstest.SourceAdmin: the admin, for checking its calls.
func sourcesModel(t *testing.T) (*rig.Rig, *accountstest.SourceAdmin) {
	t.Helper()

	admin := accountstest.NewSourceAdmin()
	admin.Setting, admin.Music = secrets.BackendKeyring, []string{"/music"}
	tested := &accountstest.TestedServer{Err: nil, Tests: 0}

	srcs := rig.Over(rig.ListingBrowser(source.LocalKey, 2, 2), rig.ListingBrowser(designtest.ServerKey, 3, 3))
	srcs[0].Status = source.StatusConnected
	srcs[0].Searcher = &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}
	srcs[1].Searcher, srcs[1].Test, srcs[1].Key, srcs[1].Name = tested, tested.Test, designtest.ServerKey, boardServerName
	srcs[1].Kind, srcs[1].Label = accounts.KindSubsonic, "Subsonic"

	r := rig.New(t, &rig.Config{
		Settings: map[string]string{settings.LocalPathsKey: "/music"},
		Options:  func(opts *tui.Options) { opts.Accounts, opts.Backend = admin, admin },
		Sources:  srcs,
	})
	r.Size(120, 36)

	return r, admin
}

// TestSourcesViewInModel covers the Sources view in the TUI.
//
// 7 reads the card details. Its keys come before the playback keys, so n opens the add source menu
// rather than skipping to the next track. Esc closes the menu. i takes a server out of search,
// which the search hears of. Removing the active server lists the local files in its place.
func TestSourcesViewInModel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, admin := sourcesModel(t)

		r.Press("]")
		require.Contains(t, r.Frame(), boardServerName+" ▾")

		r.Press(panelview.TabSources.Key())
		assert.Contains(t, r.Frame(), "/music · ", "the Local card names the music folder")
		assert.Contains(t, r.Frame(), "Sources 2 configured")

		closed := r.Frame()

		r.Press("n")
		assert.Contains(t, r.Frame(), "│ Navidrome / Subsonic │", "n opens the add source menu")
		assert.NotContains(t, closed, "│ Navidrome / Subsonic │")

		r.Press("esc")
		assert.Equal(t, closed, r.Frame(), "esc closes the menu")

		r.Press("j", "i")
		assert.Equal(t, []string{designtest.ServerKey + "=false"}, admin.Searched)

		searched(t, r, "a")
		assert.Regexp(t, boardServerName+" ─+ not in search", r.Frame(), "the search leaves the server out")
		closeSearch(t, r)
		r.Press(panelview.TabSources.Key())

		r.Press("x")
		assert.Contains(t, r.Frame(), "Remove "+boardServerName)

		r.Press("y")
		assert.Equal(t, []string{designtest.ServerKey}, admin.Removed)
		assert.Contains(t, r.Frame(), "Sources 1 configured")

		searched(t, r, "a")
		assert.Regexp(t, "Local 0 ─+", r.Frame())
		assert.NotContains(t, r.Frame(), boardServerName, "the search asks the one source left")
		closeSearch(t, r)

		r.Press("2")
		assert.Contains(t, r.Frame(), "Local ▾", "the local files take the removed server's place")
	})
}

// TestHelpOverlayInModel covers the help overlay in the TUI.
//
// ? opens it over the full layout. There it takes every key but ctrl+c, which quits. Esc closes it.
// It does not open over the mini layout or while the source menu is open. Nor does it open while
// the search input has focus, where ? types. A resize to the mini layout closes it.
func TestHelpOverlayInModel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		const help = "Keyboard shortcuts"

		r := fullTestModel(t)

		r.Update(r.Key("?"))
		require.Contains(t, r.Frame(), help)

		for _, key := range []string{"n", "q", panelview.TabQueue.Key(), "enter"} {
			assert.Nil(t, r.Pressed(key), key)
		}

		assert.Contains(t, r.Frame(), help, "the overlay takes the keys")
		assert.Contains(t, r.Lines()[0], "gofi › Albums")

		cmd := r.Update(r.Key("ctrl+c"))
		require.NotNil(t, cmd)
		assert.Equal(t, tea.Quit(), cmd(), "ctrl+c quits through the overlay")

		r.Update(r.Key("esc"))
		assert.NotContains(t, r.Frame(), help)

		r.Update(r.Key("ctrl+s"))
		r.Update(r.Key("?"))
		assert.NotContains(t, r.Frame(), help, "the source menu takes ?")
		r.Update(r.Key("esc"))

		r.Update(r.Key("/"))
		r.Update(r.Key("?"))
		assert.NotContains(t, r.Frame(), help, "the search input takes ?")
		assert.Contains(t, r.Lines()[0], "▎/ ?▏")
		r.Update(r.Key("esc"))

		r.Update(r.Key("?"))
		require.Contains(t, r.Frame(), help)

		r.Update(tea.WindowSizeMsg{Width: 37, Height: 12})
		r.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
		assert.NotContains(t, r.Frame(), help, "the mini layout closes the overlay")

		r.Update(tea.WindowSizeMsg{Width: 37, Height: 12})
		r.Update(r.Key("?"))
		r.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
		assert.NotContains(t, r.Frame(), help, "the mini layout has no overlay")
	})
}
