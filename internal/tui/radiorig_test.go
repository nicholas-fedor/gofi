// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// radioRig is a 120x36 model with the mouse on, showing the Radio view's board stations. It has a
// station editor, a directory and a noter that record what they are asked.
type radioRig struct {
	// m is the model.
	m *Model
	// ctrl is the controller mock, for setting expectations.
	ctrl *mocks.MockControls
	// editor records the stations the dialogs and Browse add, change and remove.
	editor *radio.Stations
	// dir is the directory Browse asks.
	dir *radio.Directory
	// noter records the stations played from Browse.
	noter *radio.Noter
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

	dir := radio.NewDirectory(radio.BrowseStations())
	dir.TagList = []directory.Count{{Name: "eclectic", Code: "", Stations: 1523}, {Name: "jazz", Code: "", Stations: 900}}
	dir.CountryList = []directory.Count{
		{Name: "The United Kingdom Of Great Britain And Northern Ireland", Code: "GB", Stations: 4000},
		{Name: "Nowhere", Code: "", Stations: 3},
	}
	dir.LanguageList = []directory.Count{{Name: "english", Code: "en", Stations: 20000}}

	r := &radioRig{
		m: nil, ctrl: nil, editor: radio.NewStations(), noter: radio.NewNoter(), lister: nil, dir: dir,
	}

	r.m, r.ctrl, r.lister = radioRigModel(t, RadioOptions{Stations: r.editor, Directory: r.dir, Picks: r.noter})

	return r
}

// radioRigModel builds the rig's model with the editor, directory and noter in radioOpts. The model
// is sized to 120x36 and shows the Radio view with the board's stations listed.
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

	files := &fakeBrowser{listing: library.BoardAlbums(), total: library.AlbumsCount}
	ctrl := mocks.NewMockControls(t)
	m := newModel(t.Context(), ctrl, &modelOptions{
		Listed: []source.Connection{{
			Browser: files, Key: source.LocalKey, Name: localName, Kind: source.LocalKey, Sorts: index.AlbumSorts(),
			Status: source.StatusConnected, InSearch: true,
		}},
		Themes: themes, Theme: "gofi", Appearance: "dark", Log: zerolog.Nop(), Mouse: true, Radio: radioOpts,
	})

	lister := radioBoardLister()
	useRadio(t, m, lister)

	drain(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))
	drain(t, m, send(m, tabPress(panelview.TabRadio)))
	require.True(t, viewsOf(t, m).Radio.Loaded())

	return m, ctrl, lister
}
