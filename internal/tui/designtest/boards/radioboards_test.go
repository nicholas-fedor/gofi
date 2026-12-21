// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/source"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// The Radio boards' station the cursor rests on, and the playlist the Import board reads.
const (
	// radioCursorName is the station under the cursor on every Radio board.
	radioCursorName = "NTS Radio 1"
	// importFileMode is the mode of the playlist the Import board reads.
	importFileMode = 0o600
	// importDirMode is the mode of the folders that contain the playlist.
	importDirMode = 0o700
)

// radioBoards returns how the rig builds the Radio boards that list the user's stations, each with
// NTS Radio 1 under the cursor:
//   - the Radio board.
//   - the favorites board, with FIP, NTS Radio 1, and SomaFM Groove Salad as favorites.
//   - the Add station board, with NTS Radio 2 typed in with its stream, genre, and country.
//   - the Edit station board, open on NTS Radio 1.
//   - the Import board, with the playlist read and its six stations listed.
//   - the help overlay over the Radio board.
//   - the Radio board with a right click on FIP to open its context menu.
//
// Parameters:
//   - board: the board's name.
//
// Returns:
//   - boardBuild: the build, or nil.
//   - bool: whether board is one of them.
func radioBoards(board string) (boardBuild, bool) {
	switch board {
	case "radio-120x36":
		return radioBoard(nil, nil), true
	case "radio-120x36-favorites":
		return radioBoard([]string{"FIP", radioCursorName, "SomaFM · Groove Salad"}, nil), true
	case "radio-120x36-add-station":
		return radioBoard(nil, addStation), true
	case "radio-120x36-edit-station":
		return radioBoard(nil, func(_ *testing.T, r *rig.Rig) { r.Press(keymap.Edit) }), true
	case "radio-120x36-import":
		return radioBoard(nil, importStations), true
	case "help-overlay-120x36-radio":
		return radioBoard(nil, func(_ *testing.T, r *rig.Rig) { r.Press(keymap.Help) }), true
	case "radio-120x36-context-menu":
		return radioBoard(nil, func(_ *testing.T, r *rig.Rig) { r.RightClick(contextCol, radioContextRow) }), true
	default:
		return nil, false
	}
}

// radioBoard returns the build of a Radio board.
//
// The user keeps the board's stations with the favorites given, and gofi has ffmpeg. The Radio view
// opens, and a click puts the cursor on NTS Radio 1.
//
// Then open gives the keys of the board's dialog. The board's playback snapshot comes again 42
// seconds after the TUI first heard it, so the stream title has been on air for 0:42.
//
// Parameters:
//   - favored: the names of the favorite stations.
//   - open: gives the keys that open the board's dialog, or is nil for none.
//
// Returns:
//   - boardBuild: the build.
func radioBoard(favored []string, open func(t *testing.T, r *rig.Rig)) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		cfg := designConfig(t, designSources())
		cfg.FFmpeg = radiotest.BoardFFmpeg()

		keepStations(t, cfg, favored)

		r := openBoard(t, board, width, height, cfg)
		countServer(r)

		r.Press(panelview.TabRadio.Key())
		r.Click(r.Cell(radioCursorName))

		if open != nil {
			open(t, r)
		}

		time.Sleep(radiotest.RadioAge)

		st := stateFor(board + ".txt")

		r.Send(live.StateMsg(st))

		return r
	}
}

// keepStations adds the Radio board's stations to the user's stations before the TUI is built.
//
// It adds them in the order the user added them, and makes the favored ones favorites.
//
// Parameters:
//   - t: the test.
//   - cfg: what the TUI is built over, whose session keeps the stations and whose library the
//     favorites.
//   - favored: the names of the favorite stations.
func keepStations(t *testing.T, cfg *rig.Config, favored []string) {
	t.Helper()

	lib := stations.NewLibrary(cfg.Session.Store)

	for _, station := range radiotest.BoardStations() {
		kept, err := lib.AddStation(t.Context(), station.Name, station.URL, stations.Details{
			Genre: station.Genre, Country: station.Country, Codec: station.Codec, Homepage: "", Logo: station.Logo,
			UUID: "", Kbps: station.Kbps, Variable: station.Variable,
		})
		require.NoError(t, err)

		if !slices.Contains(favored, kept.Name) {
			continue
		}

		fav := favorites.Favorite{
			Added: time.Time{}, Source: source.RadioKey, Ref: strconv.FormatInt(kept.ID, 10), Title: kept.Name,
			Artist: "", Album: "", AlbumRef: "", Year: 0, Duration: 0, Kind: favorites.KindStation, Availability: 0,
		}
		_, err = cfg.Favorites.Toggle(t.Context(), []favorites.Favorite{fav})
		require.NoError(t, err)
	}
}

// addStation opens the Add station dialog and types NTS Radio 2 in with its stream, the genre, and
// the country, which keeps the focus.
//
// Parameters:
//   - t: the test.
//   - r: the TUI, on the Radio view.
func addStation(t *testing.T, r *rig.Rig) {
	t.Helper()

	r.Press(keymap.New)
	paste(r, "NTS Radio 2")
	r.Press(keymap.NextFocus)
	paste(r, "https://stream-relay-geo.ntslive.net/stream2")
	r.Press(keymap.NextFocus)
	paste(r, "Eclectic")
	r.Press(keymap.NextFocus)
	paste(r, "GB")
}

// importStations writes the Import board's playlist to the file the board names and then opens the
// Import dialog, types the file in, and reads it.
//
// Parameters:
//   - t: the test.
//   - r: the TUI, on the Radio view.
func importStations(t *testing.T, r *rig.Rig) {
	t.Helper()

	path := filepath.Join(xdg.Home, strings.TrimPrefix(radiotest.ImportPath, "~/"))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), importDirMode))
	require.NoError(t, os.WriteFile(path, []byte(importM3U(radiotest.ImportPlaylist())), importFileMode))

	r.Press(keymap.Import)
	paste(r, radiotest.ImportPath)
	r.Press(keymap.Enter)
}

// importM3U returns an M3U playlist of entries, each with its name on its #EXTINF line.
//
// Parameters:
//   - entries: the stations, in playlist order.
//
// Returns:
//   - string: the playlist.
func importM3U(entries []stations.Entry) string {
	var m3u strings.Builder

	m3u.WriteString("#EXTM3U\n")

	for _, entry := range entries {
		m3u.WriteString("#EXTINF:-1," + entry.Name + "\n" + entry.URL + "\n")
	}

	return m3u.String()
}
