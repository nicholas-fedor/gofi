// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// The station of the Browse board that would not play.
const (
	// browseFailed is its name.
	browseFailed = "Talk Radio Europe"
	// browseFailedID is the queue entry that failed to open it.
	browseFailedID = 900
)

// errBrowseBoard is the failure of a directory that does not answer.
var errBrowseBoard = errors.New("no radio-browser server answered")

// browseBoards returns how the rig builds the Browse boards, each with the eclectic tag picked in
// Browse over the Radio view:
//   - the board whose query's 250 stations have loaded with NTS Radio 1 highlighted. NTS Radio 1
//     is a favorite station the user added, with the stream address the directory lists for it,
//     and Talk Radio Europe would not play.
//   - the same with a right click on Ellinikos 93.2, which opens its context menu.
//   - the board whose first page is still loading.
//   - the board whose directory does not answer.
//
// Parameters:
//   - board: the board's name.
//
// Returns:
//   - boardBuild: the build, or nil.
//   - bool: whether board is one of them.
func browseBoards(board string) (boardBuild, bool) {
	switch board {
	case "radio-120x36-browse":
		return loadedBrowseBoard, true
	case "radio-120x36-browse-context-menu":
		return browseContextBoard, true
	case "radio-120x36-browse-loading":
		return pickedBrowseBoard(nil, func(r *rig.Rig) { inFlight(r, keymap.Enter) }), true
	case "radio-120x36-browse-error":
		return pickedBrowseBoard(errBrowseBoard, func(r *rig.Rig) { r.Press(keymap.Enter) }), true
	default:
		return nil, false
	}
}

// browseContextBoard builds the loaded Browse board with a right click on Ellinikos 93.2, which
// moves the cursor there and opens the station's context menu below the pointer.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func browseContextBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := loadedBrowseBoard(t, board, width, height)
	r.RightClick(contextCol, browseContextRow)

	return r
}

// pickedBrowseBoard returns the build of a Browse board whose directory fails its searches with err,
// or answers them when it is nil.
//
// Browse opens, and its tag picker opens on its first choice after any. That choice is the board's
// tag, which pick picks.
//
// Parameters:
//   - err: the failure of the directory's searches, or nil.
//   - pick: picks the tag.
//
// Returns:
//   - boardBuild: the build.
func pickedBrowseBoard(err error, pick func(r *rig.Rig)) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		r := openBrowse(t, board, width, height, err)
		pick(r)

		return r
	}
}

// loadedBrowseBoard builds the Browse board whose stations have loaded.
//
// The listing loads a page each time the cursor goes to its end, until its last station shows.
// Then the cursor goes back up to NTS Radio 1.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func loadedBrowseBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := openBrowse(t, board, width, height, nil)
	r.Press(keymap.Enter)

	last := radiotest.BrowseStations()[radiotest.BrowseTotal-1].Name
	for range radiotest.BrowseTotal {
		if strings.Contains(r.Frame(), last) {
			break
		}

		r.Press(keymap.ListBottom)
	}

	require.Contains(t, r.Frame(), last, "the listing loaded to its end")
	r.Press(keymap.ListTop)
	r.Press(repeat(keymap.Down, radiotest.BrowseCursor)...)

	return r
}

// openBrowse builds the TUI of a Browse board over a directory whose searches fail with err, or
// answer when it is nil.
//
// It opens Browse from the Radio view, and the tag picker on its first choice after any.
//
// The user added NTS Radio 1 from the directory, with its stream address, and made it a favorite.
// Talk Radio Europe failed to open from Browse, as a playback snapshot says, before the board's
// own snapshot came again.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//   - err: the failure of the directory's searches, or nil.
//
// Returns:
//   - *rig.Rig: the TUI.
func openBrowse(t *testing.T, board string, width, height int, err error) *rig.Rig {
	t.Helper()

	dir := radiotest.NewDirectory(radiotest.BrowseStations())
	dir.TagList = []directory.Count{{Name: radiotest.BrowseTag, Code: "", Stations: radiotest.BrowseTotal}}

	cfg := designConfig(t, designSources())
	cfg.Directory = dir

	r := openBoard(t, board, width, height, cfg)
	countServer(r)

	if board == "radio-120x36-browse" || board == "radio-120x36-browse-context-menu" {
		keepBrowsed(t, r, cfg.Favorites)
		failBrowsed(r, board)
	}

	r.Press(panelview.TabRadio.Key(), keymap.Browse, keymap.Filter, keymap.Down)
	dir.Err = err

	return r
}

// keepBrowsed adds NTS Radio 1 to the user's stations with the stream address the directory lists
// for it, and makes it a favorite.
//
// Parameters:
//   - t: the test.
//   - r: the TUI, whose session keeps the stations.
//   - favs: the favorites library.
func keepBrowsed(t *testing.T, r *rig.Rig, favs *favorites.Library) {
	t.Helper()

	found := radiotest.BrowseStations()[radiotest.BrowseCursor]
	kept, err := stations.NewLibrary(r.Session.Store).AddStation(t.Context(), found.Name, found.StreamURL(),
		stations.Details{Genre: "", Country: "", Codec: "", Homepage: "", UUID: "", Kbps: 0, Variable: false})
	require.NoError(t, err)

	fav := favorites.Favorite{
		Added: time.Time{}, Source: source.RadioKey, Ref: strconv.FormatInt(kept.ID, 10), Title: kept.Name, Artist: "",
		Album: "", AlbumRef: "", Year: 0, Duration: 0, Kind: favorites.KindStation, Availability: 0,
	}
	_, err = favs.Toggle(t.Context(), []favorites.Favorite{fav})
	require.NoError(t, err)
}

// failBrowsed hands the TUI a playback snapshot whose error names Talk Radio Europe as a station
// that failed to open, and then the board's own snapshot again.
//
// Parameters:
//   - r: the TUI.
//   - board: the board's name, which chooses its snapshot.
func failBrowsed(r *rig.Rig, board string) {
	at := slices.IndexFunc(radiotest.BrowseStations(), func(found directory.Station) bool { return found.Name == browseFailed })
	found := radiotest.BrowseStations()[at]

	st := stateFor(board + ".txt")
	failed := st
	entry := queue.Entry{Item: stations.Item(found.Name, found.StreamURL(), "", "", 0), ID: browseFailedID}
	failed.Queue = append(slices.Clone(st.Queue), entry)
	failed.Err = &queue.PlayError{Err: errBrowseBoard, Op: "open", Title: found.Name, ID: entry.ID}

	r.Send(live.StateMsg(failed))
	r.Send(live.StateMsg(st))
}
