// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// fullTestModel builds a model at the 120x36 board's size in the dark appearance, showing the
// Queue board's queue. A mock controller with no expectations drives it.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
func fullTestModel(t *testing.T) (*Model, *mocks.MockControls) {
	t.Helper()

	m, ctrl := newTestModel(t, "dark")
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m.Update(live.StateMsg(designtest.QueueState()))

	return m, ctrl
}

// TestQueueViewKeys covers the Queue view in the model. 4 opens it with the cursor on the playing
// entry. Its keys drive the controller with that entry. The playback keys keep their meaning there.
// The list pages by the rows the panel shows.
func TestQueueViewKeys(t *testing.T) {
	t.Parallel()

	m, ctrl := fullTestModel(t)
	playing := designtest.QueueState().Queue[designtest.QueuePlaying].ID

	mock.InOrder(
		ctrl.EXPECT().Move(mock.Anything, playing, 1).Return(nil).Once(),
		ctrl.EXPECT().Move(mock.Anything, playing, -1).Return(nil).Once(),
		ctrl.EXPECT().Clear(mock.Anything).Return(nil).Once(),
		ctrl.EXPECT().Reshuffle(mock.Anything).Return(nil).Once(),
		ctrl.EXPECT().Remove(mock.Anything, playing).Return(nil).Once(),
		ctrl.EXPECT().Jump(mock.Anything, playing).Return(nil).Once(),
		ctrl.EXPECT().Next(mock.Anything).Return(nil).Once(),
	)

	press(t, m, tabPress(panelview.TabQueue))

	assert.Equal(t, panelview.TabQueue, m.view.tab)
	assert.Equal(t, m.state.Queue[designtest.QueuePlaying].Item, queueFocus(t, m))
	assert.Contains(t, plainFrame(m), "╭─ Queue 18 tracks", "the Queue panel shows")

	for _, key := range []tea.KeyPressMsg{
		keyRune('J'), keyRune('K'), keyRune('c'), keyRune('S'), keyRune('x'), {Code: tea.KeyEnter}, keyRune('n'),
	} {
		assert.Nil(t, press(t, m, key), key.String())
	}

	// At 80x24 a page is shorter than the queue. So a page up from the last entry lands on the
	// entry as many places up as the panel shows rows below its header, and on no other.
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	rows := layout.PanelHeight(24) - style.BorderCells - table.HeaderRows
	last := len(m.state.Queue) - 1
	require.Less(t, rows, last, "a page is shorter than the queue")

	press(t, m, tea.KeyPressMsg{Code: tea.KeyEnd})
	press(t, m, tea.KeyPressMsg{Code: tea.KeyPgUp})

	assert.Equal(t, m.state.Queue[last-rows].Item, queueFocus(t, m))
}

// radioModel builds a 120x36 model over a store holding one station, driven by a mock controller
// with no expectations set.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
//   - *store.Store: the store, for adding stations.
func radioModel(t *testing.T) (*Model, *mocks.MockControls, *store.Store) {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	_, err = stations.NewLibrary(db).AddStation(t.Context(), "FIP", "https://fip.example/stream.mp3", stations.Details{})
	require.NoError(t, err)

	themes, err := theme.Builtin()
	require.NoError(t, err)

	ctrl := mocks.NewMockControls(t)
	m := newModel(t.Context(), ctrl, &modelOptions{
		Listed: nil, Themes: themes, Theme: "gofi", Appearance: "dark", Log: zerolog.Nop(),
		Radio: RadioOptions{Stations: nil, Listing: stations.NewLibrary(db), Directory: nil, Picks: nil},
	})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})

	return m, ctrl, db
}

// TestRadioViewInModel covers the Radio view in the model. 5 loads the stations the first time it
// opens. n, e and i ask for their dialogs rather than reach the playback keys there. ctrl+r lists
// the stations again. Enter plays the station under the cursor. A snapshot of it streaming shows
// the NOW STREAMING block.
func TestRadioViewInModel(t *testing.T) {
	t.Parallel()

	m, ctrl, db := radioModel(t)
	station := queue.Item{
		Source: source.RadioKey, Ref: "https://fip.example/stream.mp3", Title: "FIP", Artist: "", Album: "",
		Format: audio.Format{}, Year: 0, Duration: 0,
	}

	ctrl.EXPECT().Play(mock.Anything, []queue.Item{station}, 0).Return(nil).Once()

	pressAndLoad(t, m, tabPress(panelview.TabRadio))
	assert.Contains(t, plainFrame(m), "Radio 1 station")

	for _, key := range []rune{'n', 'e', 'i'} {
		asked := press(t, m, keyRune(key))
		require.NotNil(t, asked, "the view asks for its dialog with %s", string(key))

		_, cmd := m.Update(asked)
		assert.Nil(t, cmd, string(key))
		assert.Nil(t, m.view.dialog, "a model without a station editor opens no dialog")
	}

	_, err := stations.NewLibrary(db).AddStation(t.Context(), "KEXP 90.3", "https://kexp.example/stream", stations.Details{})
	require.NoError(t, err)

	pressAndLoad(t, m, ctrlKey('r'))
	assert.Contains(t, plainFrame(m), "Radio 2 stations")

	assert.Nil(t, press(t, m, tea.KeyPressMsg{Code: tea.KeyEnter}))

	m.Update(live.StateMsg(playback.State{
		Queue: []queue.Entry{{Item: station, ID: 1}}, Current: 1, StreamTitle: "Le jazz", Volume: 1,
		Status: playback.StatusPlaying,
	}))
	assert.Contains(t, plainFrame(m), "NOW STREAMING")

	pressAndLoad(t, m, keyRune('2'))
	pressAndLoad(t, m, tabPress(panelview.TabRadio))
	assert.Contains(t, plainFrame(m), "Radio 2 stations", "the stations stay loaded")
}

// sourcesModel builds a 120x36 model over the local files and one server, whose Sources view
// changes them through a fake admin. A mock controller with no expectations drives it.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Model: the model.
//   - *accountstest.SourceAdmin: the admin, for checking its calls.
func sourcesModel(t *testing.T) (*Model, *accountstest.SourceAdmin) {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	admin := accountstest.NewSourceAdmin()
	admin.Setting, admin.Music = secrets.BackendKeyring, []string{"/music"}
	tested := &accountstest.TestedServer{Err: nil, Tests: 0}
	lineup := []source.Connection{
		{
			Browser: listingBrowser(source.LocalKey, 2, 2), Searcher: nil, Err: nil, Key: source.LocalKey, Name: localName,
			Kind: source.LocalKey, Status: source.StatusConnected, InSearch: true,
		},
		{
			Browser: listingBrowser(designtest.ServerKey, 3, 3), Searcher: tested, Test: tested.Test, Err: nil,
			Key:  designtest.ServerKey,
			Name: boardServerName, Kind: accounts.KindSubsonic, Label: "Subsonic", Status: source.StatusUnchecked, InSearch: true,
		},
	}

	m := newModel(t.Context(), mocks.NewMockControls(t), &modelOptions{
		Listed: lineup, Themes: themes, Theme: "gofi", Appearance: "dark", Log: zerolog.Nop(), Admin: admin,
	})
	drain(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))

	return m, admin
}

// TestSourcesViewInModel covers the Sources view in the model. 6 reads the card details. Its keys
// come before the playback keys, so n opens the add source menu rather than skipping to the next
// track. Esc closes the menu. i takes a server out of search, which the search hears of. Removing
// the active server lists the local files in its place.
func TestSourcesViewInModel(t *testing.T) {
	t.Parallel()

	m, admin := sourcesModel(t)

	pressAndLoad(t, m, keyRune(']'))
	require.Equal(t, boardServerName, m.view.albums.Source())

	pressAndLoad(t, m, tabPress(panelview.TabSources))
	assert.Contains(t, plainFrame(m), "/music · ", "the Local card names the music folder")
	assert.Contains(t, plainFrame(m), "Sources 2 configured")

	pressAndLoad(t, m, keyRune('n'))
	assert.True(t, m.view.sources.MenuOpen(), "n opens the add source menu")

	pressAndLoad(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.False(t, m.view.sources.MenuOpen(), "esc closes the menu")

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyRune('i'))
	assert.Equal(t, []string{designtest.ServerKey + "=false"}, admin.Searched)
	assert.False(t, m.lineup.Participants()[1].InSearch, "the search leaves the server out")

	pressAndLoad(t, m, keyRune('x'))
	assert.Contains(t, plainFrame(m), "Remove "+boardServerName)

	pressAndLoad(t, m, keyRune('y'))
	assert.Equal(t, []string{designtest.ServerKey}, admin.Removed)
	assert.Equal(t, localName, m.view.albums.Source(), "the local files take the removed server's place")
	assert.Contains(t, plainFrame(m), "Sources 1 configured")
	assert.Len(t, m.lineup.Participants(), 1, "the search asks the one source left")
}

// TestHelpOverlayInModel covers the help overlay in the model. ? opens it over the full layout,
// where it takes every key but ctrl+c, which quits. Esc closes it. It does not open over the mini
// layout or while the source menu is open. Nor does it open while the search input has focus, where
// ? types. A resize to the mini layout closes it.
func TestHelpOverlayInModel(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)

	press(t, m, keyRune('?'))
	require.True(t, m.view.help.Open)
	assert.Contains(t, plainFrame(m), "Keyboard shortcuts")

	for _, key := range []tea.KeyPressMsg{keyRune('n'), keyRune('q'), tabPress(panelview.TabQueue), {Code: tea.KeyEnter}} {
		assert.Nil(t, press(t, m, key), key.String())
	}

	assert.True(t, m.view.help.Open, "the overlay takes the keys")
	assert.Equal(t, panelview.TabAlbums, m.view.tab)

	_, cmd := m.Update(ctrlKey('c'))
	require.NotNil(t, cmd)
	assert.Equal(t, tea.Quit(), cmd(), "ctrl+c quits through the overlay")

	press(t, m, keyCode(tea.KeyEscape))
	assert.False(t, m.view.help.Open)

	m.Update(ctrlKey('s'))
	press(t, m, keyRune('?'))
	assert.False(t, m.view.help.Open, "the source menu takes ?")
	press(t, m, keyCode(tea.KeyEscape))

	press(t, m, keyRune('/'))
	press(t, m, keyRune('?'))
	assert.False(t, m.view.help.Open, "the search input takes ?")
	assert.Contains(t, headerRow(m), "▎/ ?▏")
	press(t, m, keyCode(tea.KeyEscape))

	press(t, m, keyRune('?'))
	require.True(t, m.view.help.Open)

	m.Update(tea.WindowSizeMsg{Width: 37, Height: 12})
	assert.False(t, m.view.help.Open, "the mini layout closes the overlay")

	press(t, m, keyRune('?'))
	assert.False(t, m.view.help.Open, "the mini layout has no overlay")
}
