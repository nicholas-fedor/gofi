// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/sources/roster"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// radioRig is a 120x36 model with the mouse on, showing the Radio view's board stations, with a
// station editor, a directory and a noter that record what they are asked.
type radioRig struct {
	// m is the model.
	m *Model
	// ctrl is the controller mock, for setting expectations.
	ctrl *mocks.MockControls
	// editor records the stations the dialogs and Browse add, change and remove.
	editor *designtest.Stations
	// dir is the directory Browse asks.
	dir *designtest.Directory
	// noter records the stations played from Browse.
	noter *designtest.Noter
	// lister lists the Radio view's stations.
	lister *fakeRadioLister
}

// newRadioRig builds the rig on the Radio view. The directory finds the Browse board's stations
// and lists a few tags, countries and languages.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *radioRig: the rig.
func newRadioRig(t *testing.T) *radioRig {
	t.Helper()

	dir := designtest.NewDirectory(designtest.BrowseStations())
	dir.TagList = []browser.Count{{Name: "eclectic", Code: "", Stations: 1523}, {Name: "jazz", Code: "", Stations: 900}}
	dir.CountryList = []browser.Count{
		{Name: "The United Kingdom Of Great Britain And Northern Ireland", Code: "GB", Stations: 4000},
		{Name: "Nowhere", Code: "", Stations: 3},
	}
	dir.LanguageList = []browser.Count{{Name: "english", Code: "en", Stations: 20000}}

	r := &radioRig{
		m: nil, ctrl: nil, editor: designtest.NewStations(), noter: designtest.NewNoter(), lister: nil, dir: dir,
	}

	r.m, r.ctrl, r.lister = radioRigModel(t, RadioOptions{Stations: r.editor, Directory: r.dir, Picks: r.noter})

	return r
}

// radioRigModel builds the rig's model with radio's editor, directory and noter, sized to 120x36,
// on the Radio view with the board's stations listed.
//
// Parameters:
//   - t: the test.
//   - radioOpts: what the Radio view's dialogs and Browse work with.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock.
//   - *fakeRadioLister: the lister of the Radio view's stations.
func radioRigModel(t *testing.T, radioOpts RadioOptions) (*Model, *mocks.MockControls, *fakeRadioLister) {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	files := &fakeBrowser{listing: designtest.BoardAlbums(), total: designtest.AlbumsCount}
	ctrl := mocks.NewMockControls(t)
	m := newModel(t.Context(), ctrl, &modelOptions{
		Sources: []roster.Source{{
			Browser: files, Key: sources.LocalKey, Name: localName, Kind: sources.LocalKey, Sorts: local.AlbumSorts(),
			Status: accounts.StatusConnected, InSearch: true,
		}},
		Themes: themes, Theme: "gofi", Appearance: "dark", Log: zerolog.Nop(), Mouse: true, Radio: radioOpts,
	})

	lister := &fakeRadioLister{stations: radioBoardStations(), mu: sync.Mutex{}}
	m.view.radio = newRadioView(m, lister.list)

	drain(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))
	drain(t, m, send(m, tabPress(tabRadio)))
	require.True(t, m.view.radio.Loaded())

	return m, ctrl, lister
}

// key sends a key press by name, such as enter or ctrl+r, and runs what it starts.
//
// Parameters:
//   - t: the test.
//   - key: the key's name.
func (r *radioRig) key(t *testing.T, key string) {
	t.Helper()

	drain(t, r.m, send(r.m, namedKey(key)))
}

// typeText types text one key press at a time and returns the command of the last press, without
// running it.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: the last press's command.
func (r *radioRig) typeText(text string) tea.Cmd {
	var cmd tea.Cmd

	for _, char := range text {
		cmd = send(r.m, keyRune(char))
	}

	return cmd
}

// screen returns the frame the model draws, as plain text.
//
// Returns:
//   - string: the frame.
func (r *radioRig) screen() string {
	return r.m.frame().Plain()
}

// namedKey returns the key press of a key name, as [tea.KeyPressMsg.String] names it.
//
// Parameters:
//   - key: the name, such as enter, esc, ctrl+r or a.
//
// Returns:
//   - tea.KeyPressMsg: the key press.
func namedKey(key string) tea.KeyPressMsg {
	switch key {
	case keymap.Enter:
		return keyCode(tea.KeyEnter)
	case keymap.Esc:
		return keyCode(tea.KeyEscape)
	case keymap.Down:
		return keyCode(tea.KeyDown)
	case keymap.Up:
		return keyCode(tea.KeyUp)
	case keymap.Left:
		return keyCode(tea.KeyLeft)
	case keymap.Right:
		return keyCode(tea.KeyRight)
	case keymap.NextFocus:
		return keyCode(tea.KeyTab)
	case keymap.Space:
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case keymap.Backspace:
		return keyCode(tea.KeyBackspace)
	case keymap.Refresh:
		return ctrlKey('r')
	case keymap.SortMenu:
		return ctrlKey('o')
	case keymap.Quit:
		return ctrlKey('c')
	default:
		return keyRune([]rune(key)[0])
	}
}
