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
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	stationdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/station"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/stationimport"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radiobrowse"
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

	st := radioScreenPlayback()
	vw.tab = tabRadio
	vw.radio = radioBoardView(t, &st)

	switch board {
	case "radio-120x36-add-station":
		vw.dialog = addStationBoard(t)
	case "radio-120x36-edit-station":
		vw.dialog = editStationBoard(t)
	case "radio-120x36-import":
		vw.dialog = importBoard(t, vw.radio.Stations())
	case "radio-120x36-browse", "radio-120x36-browse-loading", "radio-120x36-browse-error":
		vw.browse = browseBoard(t, board)
		favorBrowseBoard(t, vw, &st, board)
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
		Adder: designtest.NewStations(), Editor: nil, Remover: nil, Run: testRun(t),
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
//
// Returns:
//   - *stationdialog.Dialog: the dialog.
func editStationBoard(t *testing.T) *stationdialog.Dialog {
	t.Helper()

	listed := radioBoardStations()[designtest.RadioCursor]
	listed.URL = "https://stream-relay-geo.ntslive.net/stream"
	station := editedStation(&listed)
	editor := designtest.NewStations()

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

	editor := designtest.NewStations()
	editor.Playlist = designtest.ImportPlaylist()

	known := make([]stations.Entry, 0, len(listed))
	for i := range listed {
		known = append(known, stations.Entry{Name: listed[i].Name, URL: listed[i].URL})
	}

	d := stationimport.New(stationimport.Deps{Importer: editor, Run: testRun(t)}, known)
	d.Paste(designtest.ImportPath)

	cmd, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, cmd)

	_, _, ok := d.Land(cmd())
	require.True(t, ok)

	return d
}

// browseBoard returns Browse open on the Radio view as the Browse boards show it, with the eclectic
// tag picked. The query's 250 stations have loaded with NTS Radio 1 highlighted, or the first page
// is still on its way, or it failed.
//
// Parameters:
//   - t: the test.
//   - board: the board's name.
//
// Returns:
//   - *radiobrowse.State: Browse.
func browseBoard(t *testing.T, board string) *radiobrowse.State {
	t.Helper()

	dir := designtest.NewDirectory(designtest.BrowseStations())
	dir.TagList = []directory.Count{{Name: designtest.BrowseTag, Code: "", Stations: designtest.BrowseTotal}}

	bs := radiobrowse.New(t.Context(), radiobrowse.Deps{
		Directory: dir, Noter: nil, Adder: nil, Ctrl: nil, Run: testRun(t), Call: testCall(t),
	})

	bs.Resize(designtest.RadioPanel().Height - style.BorderCells)
	settleBrowse(t, bs, bs.Open())

	// The tag picker's first choice after any is the board's tag.
	settleBrowse(t, bs, keyOfBrowse(t, bs, radiobrowse.FilterKey))
	settleBrowse(t, bs, bs.PickKey(keymap.Down))

	picked := bs.PickKey(keymap.Enter)

	switch board {
	case "radio-120x36-browse":
		settleBrowse(t, bs, picked)

		// The end of the listing loads as the cursor reaches it, page by page.
		last := designtest.BrowseStations()[designtest.BrowseTotal-1].Name
		for at, ok := bs.Station(); !ok || at.Name != last; at, ok = bs.Station() {
			settleBrowse(t, bs, keyOfBrowse(t, bs, "G"))
		}

		settleBrowse(t, bs, keyOfBrowse(t, bs, "g"))

		for range designtest.BrowseCursor {
			settleBrowse(t, bs, keyOfBrowse(t, bs, keymap.Down))
		}
	case "radio-120x36-browse-loading":
		// The first page stays on its way.
	default:
		dir.Err = errBrowseBoard
		settleBrowse(t, bs, picked)
	}

	return bs
}

// keyOfBrowse hands a key Browse takes to it.
//
// Parameters:
//   - t: the test.
//   - bs: Browse.
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts.
func keyOfBrowse(t *testing.T, bs *radiobrowse.State, key string) tea.Cmd {
	t.Helper()

	cmd, ok := bs.Key(key)
	require.True(t, ok, "Browse takes %s", key)

	return cmd
}

// favorBrowseBoard makes NTS Radio 1, the station under the Browse board's cursor, a favorite
// station the user added. The station keeps the stream address the directory lists for it. This is
// on the board whose stations have loaded. On that board Talk Radio Europe would not play.
//
// Parameters:
//   - t: the test.
//   - vw: the TUI state, whose Radio view lists the stations.
//   - st: the playback state the Radio view observes.
//   - board: the board's name.
func favorBrowseBoard(t *testing.T, vw *view, st *playback.State, board string) {
	t.Helper()

	if board != "radio-120x36-browse" {
		return
	}

	found := designtest.BrowseStations()[designtest.BrowseCursor]
	listed := radioBoardStations()

	for i := range listed {
		if listed[i].Name == found.Name {
			listed[i].URL, listed[i].Favorite = found.StreamURL(), true
		}
	}

	vw.radio = radioViewOf(t, st, listed, designtest.RadioCursor)

	failBrowseStation(vw.radio, st, browseFailed)
}

// failBrowseStation has the Radio view see a station of Browse fail to open, as a snapshot whose
// error names it shows. Then the view sees the board's own snapshot again.
//
// Parameters:
//   - rv: the Radio view.
//   - st: the board's playback state.
//   - name: the station Browse lists that would not play.
func failBrowseStation(rv *radio.State, st *playback.State, name string) {
	at := slices.IndexFunc(designtest.BrowseStations(), func(found directory.Station) bool { return found.Name == name })
	found := designtest.BrowseStations()[at]

	failed := *st
	entry := playback.Entry{Item: stations.Item(found.Name, found.StreamURL(), "", 0), ID: browseFailedID}
	failed.Queue = append(slices.Clone(st.Queue), entry)
	failed.Err = &playback.PlayError{Err: errBrowseBoard, Op: "open", Title: found.Name, ID: entry.ID}

	rv.Observe(&failed)
	rv.Observe(st)
}
