// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	stationdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/station"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/stationimport"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// The station of the Browse board that would not play.
const (
	// browseFailed is its name.
	browseFailed = "Talk Radio Europe"
	// browseFailedID is the queue entry that failed to open it.
	browseFailedID = 900
)

// errBrowseBoard stands in for a directory that does not answer.
var errBrowseBoard = errors.New("no radio-browser server answered")

// radioBoard sets up the TUI state of the Radio boards that open a dialog over the Radio board
// or show Browse in its place.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is one of those boards.
func radioBoard(t *testing.T, vw *view, board string) bool {
	t.Helper()

	if !strings.HasPrefix(board, "radio-120x36-") {
		return false
	}

	st := radiotest.ScreenPlayback()
	vw.tab = panelview.TabRadio
	vw.radio = radioBoardView(t, &st)

	switch board {
	case "radio-120x36-add-station":
		showDialog(vw, addStationBoard(t))
	case "radio-120x36-edit-station":
		showDialog(vw, editStationBoard(t, vw.radio.Stations()[radiotest.RadioCursor]))
	case "radio-120x36-import":
		showDialog(vw, importBoard(t, vw.radio.Stations()))
	case "radio-120x36-browse", "radio-120x36-browse-loading", "radio-120x36-browse-error":
		vw.radio = browseBoard(t, &st, board)
	default:
		return false
	}

	vw.register(panelview.TabRadio, vw.radio)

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

// browseBoard returns the Radio view with Browse open as the Browse boards show it, with the
// eclectic tag picked. The query's 250 stations have loaded with NTS Radio 1 highlighted, or the
// first page is still on its way, or it failed. On the board whose stations have loaded, NTS
// Radio 1 is a favorite station the user added, with the stream address the directory lists for
// it, and Talk Radio Europe would not play.
//
// Parameters:
//   - t: the test.
//   - st: the board's playback state.
//   - board: the board's name.
//
// Returns:
//   - *radio.State: the view.
func browseBoard(t *testing.T, st *playback.State, board string) *radio.State {
	t.Helper()

	dir := radiotest.NewDirectory(radiotest.BrowseStations())
	dir.TagList = []directory.Count{{Name: radiotest.BrowseTag, Code: "", Stations: radiotest.BrowseTotal}}

	lister := radioBoardLister()

	if board == "radio-120x36-browse" {
		found := radiotest.BrowseStations()[radiotest.BrowseCursor]

		for i := range lister.stations {
			if lister.stations[i].Name == found.Name {
				lister.stations[i].URL = found.StreamURL()
				lister.favorites[lister.stations[i].ID] = true
			}
		}
	}

	rs := radioViewOf(t, st, lister, dir, radiotest.RadioCursor)

	if board == "radio-120x36-browse" {
		failBrowseStation(rs, st, browseFailed)
	}

	settleRadio(t, rs, keyOfRadio(t, rs, keymap.Browse))

	// The tag picker's first choice after any is the board's tag.
	settleRadio(t, rs, keyOfRadio(t, rs, keymap.Filter))
	settleRadio(t, rs, keyOfRadio(t, rs, keymap.Down))

	picked := keyOfRadio(t, rs, keymap.Enter)

	switch board {
	case "radio-120x36-browse":
		settleRadio(t, rs, picked)

		// The end of the listing loads as the cursor reaches it, page by page.
		last := radiotest.BrowseStations()[radiotest.BrowseTotal-1].Name
		for row, ok := rs.Focused(); !ok || row.Found.Name != last; row, ok = rs.Focused() {
			settleRadio(t, rs, keyOfRadio(t, rs, "G"))
		}

		settleRadio(t, rs, keyOfRadio(t, rs, "g"))

		for range radiotest.BrowseCursor {
			settleRadio(t, rs, keyOfRadio(t, rs, keymap.Down))
		}
	case "radio-120x36-browse-loading":
		// The first page stays on its way.
	default:
		dir.Err = errBrowseBoard
		settleRadio(t, rs, picked)
	}

	return rs
}

// keyOfRadio hands a key the Radio view takes to it.
//
// Parameters:
//   - t: the test.
//   - rs: the view.
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts.
func keyOfRadio(t *testing.T, rs *radio.State, key string) tea.Cmd {
	t.Helper()

	cmd, ok := rs.Key(key, "")
	require.True(t, ok, "the Radio view takes %s", key)

	return cmd
}

// failBrowseStation has the Radio view see a station of Browse fail to open, as a snapshot whose
// error names it shows. Then the view sees the board's own snapshot again.
//
// Parameters:
//   - rv: the Radio view.
//   - st: the board's playback state.
//   - name: the station Browse lists that would not play.
func failBrowseStation(rv *radio.State, st *playback.State, name string) {
	at := slices.IndexFunc(radiotest.BrowseStations(), func(found directory.Station) bool { return found.Name == name })
	found := radiotest.BrowseStations()[at]

	failed := *st
	entry := queue.Entry{Item: stations.Item(found.Name, found.StreamURL(), "", 0), ID: browseFailedID}
	failed.Queue = append(slices.Clone(st.Queue), entry)
	failed.Err = &queue.PlayError{Err: errBrowseBoard, Op: "open", Title: found.Name, ID: entry.ID}

	observeRadio(rv, &failed)
	observeRadio(rv, st)
}
