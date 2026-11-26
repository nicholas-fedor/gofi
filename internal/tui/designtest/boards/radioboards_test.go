// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	stationdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/station"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/stationimport"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// radioBoard sets up the TUI state of the Radio boards that open a dialog over the Radio board.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is one of those boards.
func radioBoard(t *testing.T, vw *boardState, board string) bool {
	t.Helper()

	if !strings.HasPrefix(board, "radio-120x36-") {
		return false
	}

	st := radiotest.ScreenPlayback()
	vw.tab = panelview.TabRadio
	vw.views.Radio = radioBoardView(t, &st)

	switch board {
	case "radio-120x36-add-station":
		showDialog(vw, addStationBoard(t))
	case "radio-120x36-edit-station":
		showDialog(vw, editStationBoard(t, vw.views.Radio.Stations()[radiotest.RadioCursor]))
	case "radio-120x36-import":
		showDialog(vw, importBoard(t, vw.views.Radio.Stations()))
	default:
		return false
	}

	return true
}

// addStationBoard returns the Add station dialog the board shows, through the keys a user would
// give it. NTS Radio 2 is typed in with its stream, the genre and the country. The focus is in the
// Country field.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *stationdialog.Dialog: the dialog.
func addStationBoard(t *testing.T) *stationdialog.Dialog {
	t.Helper()

	d := stationdialog.New(stationdialog.Deps{
		Adder: radiotest.NewStations(), Editor: nil, Remover: nil, Run: testRun(t),
	})
	d.Paste("NTS Radio 2")
	d.Key(keymap.Enter, "")
	d.Paste("https://stream-relay-geo.ntslive.net/stream2")
	d.Key(keymap.NextFocus, "")
	d.Paste("Eclectic")
	d.Key(keymap.NextFocus, "")
	d.Paste("GB")

	return d
}

// editStationBoard returns the Edit station dialog the board shows. It holds NTS Radio 1 with its
// stream, its genre and its country. The focus is in the Name field.
//
// Parameters:
//   - t: the test.
//   - listed: NTS Radio 1, as the Radio view lists it.
//
// Returns:
//   - *stationdialog.Dialog: the dialog.
func editStationBoard(t *testing.T, listed radio.Station) *stationdialog.Dialog {
	t.Helper()

	listed.URL = "https://stream-relay-geo.ntslive.net/stream"
	station := stationdialog.Station{Name: listed.Name, URL: listed.URL, Genre: listed.Genre, Country: listed.Country}
	editor := radiotest.NewStations()

	return stationdialog.NewEdit(stationdialog.Deps{Adder: nil, Editor: editor, Remover: editor, Run: testRun(t)},
		&station)
}

// importBoard returns the Import dialog the board shows. The playlist is read, and its six stations
// are listed. Groove Salad and KEXP 90.3, which the Radio board lists, are marked and unchecked.
//
// Parameters:
//   - t: the test.
//   - listed: the stations the Radio view lists.
//
// Returns:
//   - *stationimport.Dialog: the dialog.
func importBoard(t *testing.T, listed []radio.Station) *stationimport.Dialog {
	t.Helper()

	editor := radiotest.NewStations()
	editor.Playlist = radiotest.ImportPlaylist()

	known := make([]stations.Entry, 0, len(listed))
	for i := range listed {
		known = append(known, stations.Entry{Name: listed[i].Name, URL: listed[i].URL})
	}

	d := stationimport.New(stationimport.Deps{Importer: editor, Run: testRun(t)}, known)
	d.Paste(radiotest.ImportPath)

	cmd, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, cmd)

	_, _, ok := d.Land(cmd())
	require.True(t, ok)

	return d
}
