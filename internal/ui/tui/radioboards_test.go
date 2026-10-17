// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	stationdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/station"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/stationimport"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// The Radio boards' samples, from the 120x36 frames.
const (
	// browseBoardCursor is the station the Browse board highlights, NTS Radio 1.
	browseBoardCursor = 10
	// browseBoardTag is the tag the Browse boards filter by.
	browseBoardTag = "eclectic"
	// importBoardPath is the playlist the Import board reads.
	importBoardPath = "~/Music/radio/stations.m3u"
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
		vw.dialog = importBoard(t, vw.radio.stations)
	case "radio-120x36-browse", "radio-120x36-browse-loading", "radio-120x36-browse-error":
		browseBoard(t, vw.radio, board)
	default:
		return false
	}

	return true
}

// addStationBoard returns the Add station dialog the board shows, through the keys a user
// would give it: NTS Radio 2 typed in, with its stream, the genre and the country, and the focus
// in the Country field.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *stationdialog.Dialog: the dialog.
func addStationBoard(t *testing.T) *stationdialog.Dialog {
	t.Helper()

	d := stationdialog.New(stationdialog.Deps{Adder: newFakeEditor(), Editor: nil, Remover: nil, Run: testRun(t)})
	d.Paste("NTS Radio 2")
	d.Key(keymap.Enter, "")
	d.Paste("https://stream-relay-geo.ntslive.net/stream2")
	d.Key(keymap.NextFocus, "")
	d.Paste("Eclectic")
	d.Key(keymap.NextFocus, "")
	d.Paste("GB")

	return d
}

// editStationBoard returns the Edit station dialog the board shows: NTS Radio 1 with its stream,
// its genre and its country, and the focus in the Name field.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *stationdialog.Dialog: the dialog.
func editStationBoard(t *testing.T) *stationdialog.Dialog {
	t.Helper()

	listed := radioBoardStations()[radioBoardCursor]
	listed.url = "https://stream-relay-geo.ntslive.net/stream"
	station := editedStation(&listed)
	editor := newFakeEditor()

	return stationdialog.NewEdit(stationdialog.Deps{Adder: nil, Editor: editor, Remover: editor, Run: testRun(t)},
		&station)
}

// importBoard returns the Import dialog the board shows: the playlist read, its six stations
// listed, and Groove Salad and KEXP 90.3, which the Radio board lists, marked and unchecked.
//
// Parameters:
//   - t: the test.
//   - listed: the stations the Radio view lists.
//
// Returns:
//   - *stationimport.Dialog: the dialog.
func importBoard(t *testing.T, listed []radioStation) *stationimport.Dialog {
	t.Helper()

	editor := newFakeEditor()
	editor.playlist = importBoardPlaylist()

	known := make([]stations.Entry, 0, len(listed))
	for i := range listed {
		known = append(known, stations.Entry{Name: listed[i].name, URL: listed[i].url})
	}

	d := stationimport.New(stationimport.Deps{Importer: editor, Run: testRun(t)}, known)
	d.Paste(importBoardPath)

	cmd, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, cmd)

	_, _, ok := d.Land(cmd())
	require.True(t, ok)

	return d
}

// browseBoard opens Browse on the Radio view as the Browse boards show it: the eclectic tag
// picked, and the query's 250 stations loaded with NTS Radio 1 highlighted, or its first page
// still on its way, or failed.
//
// Parameters:
//   - t: the test.
//   - rs: the Radio view.
//   - board: the board's name.
func browseBoard(t *testing.T, rs *radioState, board string) {
	t.Helper()

	rs.finder = radioFinder{root: t.Context(), dir: &fakeDirectory{}, noter: nil, adder: nil}
	rs.browse = newBrowseState(&rs.finder, rs.player, rs.run)
	rs.browseOpen = true

	bs := rs.browse
	bs.filters.tag = browseBoardTag
	bs.resize(rs.rows - browseHead)

	switch board {
	case "radio-120x36-browse":
		found := browseBoardStations()
		for index := 0; index*paging.DefaultPageSize < len(found); index++ {
			page := found[index*paging.DefaultPageSize : min((index+1)*paging.DefaultPageSize, len(found))]
			deliver(bs.results, index, sources.Page[browser.Station]{Items: page, Total: sources.TotalUnknown})
		}

		bs.pos = paging.Position{Cursor: browseBoardCursor, Offset: 0}
		favorBrowseBoard(rs, &found[browseBoardCursor])
	case "radio-120x36-browse-loading":
		bs.results.Missing(0, bs.rows)
	default:
		bs.results.Missing(0, bs.rows)
		bs.results.Fail(0, errBrowseBoard)
	}
}

// favorBrowseBoard makes the station under the Browse board's cursor, NTS Radio 1, a favorite
// station the user added, with the stream address the directory lists for it.
//
// Parameters:
//   - rs: the Radio view.
//   - found: the station, as the directory lists it.
func favorBrowseBoard(rs *radioState, found *browser.Station) {
	for i := range rs.stations {
		if rs.stations[i].name == found.Name {
			rs.stations[i].url, rs.stations[i].favorite = found.StreamURL(), true
		}
	}
}
