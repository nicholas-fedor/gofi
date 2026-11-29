// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// errEditor stands in for a station the editor refuses.
var errEditor = errors.New("the station editor refused")

// TestRadioKeysOpenDialogs covers n, e and i opening their dialogs over the Radio view.
//
// The dialogs are Add station, Edit station and Import. e opens on the station under the cursor.
// The dialogs' esc closes them.
func TestRadioKeysOpenDialogs(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRadioRig(t)
		r.editor.Playlist = radiotest.ImportPlaylist()
		listed := r.Lines()

		r.Press(keymap.New)
		assert.Contains(t, frame(r.Rig), "╭─ Add station ─")

		r.Press(keymap.Esc)
		require.Equal(t, listed, r.Lines())

		r.Press(keymap.Down, keymap.Edit)
		assert.Contains(t, frame(r.Rig), "╭─ Edit station ─")
		assert.Contains(t, frame(r.Rig), " Radio Paradise · Main Mix▏", "e edits the station under the cursor")

		r.Press(keymap.Esc, keymap.Import)
		require.Contains(t, frame(r.Rig), "╭─ Import M3U/PLS ─")

		r.typeText("/radio.m3u")
		r.Press(keymap.Enter)
		assert.Contains(t, frame(r.Rig), "□ KEXP 90.3", "the stations listed are known to the import")
	})
}

// TestRadioKeysWithoutEditor covers a TUI with no station editor and no directory.
//
// n, e and i ask for dialogs the TUI does not open but go no further, so n does not skip the
// track. b offers no Browse.
func TestRadioKeysWithoutEditor(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := radioRigModel(t, assembly.RadioOptions{Stations: nil, Listing: nil, Directory: nil, Picks: nil})
		listed := r.Lines()

		for _, key := range []string{keymap.New, keymap.Edit, keymap.Import, keymap.Browse} {
			r.Press(key)
			assert.Equal(t, listed, r.Lines(), key)
		}

		r.Ctrl.AssertNotCalled(t, "Next")
		assert.Equal(t, []string{radio.Title}, crumbs(r))
	})
}

// TestRadioEditOnEmptyList covers e on a list with no station opening nothing.
func TestRadioEditOnEmptyList(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRadioRig(t)
		r.lister.listed = nil
		r.Send(ask.ChangedMsg{Kind: changes.KindStations})
		require.Contains(t, frame(r.Rig), "╭─ Radio 0 stations")

		listed := r.Lines()

		r.Press(keymap.Edit)
		assert.Equal(t, listed, r.Lines())
	})
}

// TestRadioAddStationFlow covers the Add station dialog adding a station through the editor with
// its genre and country, and the Radio list loading the stations again.
func TestRadioAddStationFlow(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRadioRig(t)
		boxes := strings.Count(frame(r.Rig), "╭─")

		r.Press(keymap.New)
		r.typeText("NTS Radio 2")
		r.Press(keymap.NextFocus)
		r.typeText("https://stream-relay-geo.ntslive.net/stream2")
		r.Press(keymap.NextFocus)
		r.typeText("Eclectic")
		r.Press(keymap.NextFocus)
		r.typeText("GB")

		r.lister.add(&stations.Station{Name: "NTS Radio 2", ID: 99})
		r.Press(keymap.Enter)

		assert.Equal(t, boxes, strings.Count(frame(r.Rig), "╭─"), "the dialog closes once the station is added")
		assert.Equal(t, []string{"NTS Radio 2=https://stream-relay-geo.ntslive.net/stream2"}, r.editor.Added)
		assert.Equal(t, stations.Details{Genre: "Eclectic", Country: "GB"}, r.editor.Details[0])
		assert.Contains(t, frame(r.Rig), fmt.Sprintf("╭─ Radio %d stations", len(radiotest.BoardStations())+1),
			"the stations load again")
		assert.Contains(t, frame(r.Rig), "│  NTS Radio 2 ")
	})
}

// TestRadioEditAndRemove covers the Edit station dialog saving a change and removing a station.
//
// The dialog saves a change under the station's old name. Its Remove button opens the remove
// dialog in its place. That dialog's y removes the station and loads the stations again.
func TestRadioEditAndRemove(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRadioRig(t)
		listed := r.Lines()

		r.Press(keymap.Edit, keymap.Backspace, keymap.Enter, keymap.Enter)
		assert.Equal(t, listed, r.Lines(), "no dialog stays open once the change is saved")
		require.Len(t, r.editor.Updates, 1)
		assert.Equal(t, "SomaFM · Groove Salad", r.editor.Updates[0].Was)
		assert.Equal(t, "SomaFM · Groove Sala", r.editor.Updates[0].Change.Name)

		r.Press(keymap.Edit)
		require.Contains(t, frame(r.Rig), "╭─ Edit station")
		require.Contains(t, frame(r.Rig), " SomaFM · Groove Salad▏")

		r.Click(r.Cell("Remove"))
		assert.NotContains(t, frame(r.Rig), "╭─ Edit station", "Remove asks first")
		assert.Contains(t, frame(r.Rig), "Remove SomaFM · Groove Salad")

		r.Press("y")
		assert.Equal(t, listed, r.Lines(), "no dialog stays open once the station is removed")
		assert.Equal(t, []string{"SomaFM · Groove Salad"}, r.editor.Removed)
	})
}

// TestRadioBrowseOpens covers b opening Browse in the Radio list's place.
//
// Browse asks its first query only then. The breadcrumb names Browse. Esc goes back to the list.
// b again keeps the stations found without asking the directory again.
func TestRadioBrowseOpens(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRadioRig(t)
		assert.Empty(t, r.dir.Asked(), "nothing reaches the directory before Browse opens")

		r.Press(keymap.Browse)
		assert.Equal(t, []string{radio.Title, browse.Title}, crumbs(r.Rig))
		assert.Contains(t, frame(r.Rig), "gofi › Radio › Browse")
		assert.Contains(t, frame(r.Rig), "Browse 100+ stations", "the first page leaves the end unknown")
		assert.Contains(t, frame(r.Rig), "1–22 of 100+")

		asked := len(r.dir.Asked())
		require.Positive(t, asked)

		r.Press(keymap.Esc)
		assert.Equal(t, []string{radio.Title}, crumbs(r.Rig))
		assert.Contains(t, frame(r.Rig), "Radio 9 stations")

		r.Press(keymap.Browse)
		assert.Equal(t, []string{radio.Title, browse.Title}, crumbs(r.Rig))
		assert.Len(t, r.dir.Asked(), asked, "Browse keeps its stations")

		r.Press("2")
		assert.Equal(t, []string{albums.Tab().Title}, crumbs(r.Rig), "the breadcrumb follows the open view")
	})
}

// TestRadioBrowseTyping covers the search field taking every key but ctrl+c while it has focus.
//
// The playback and view keys type. ? types rather than opening the help. A paste lands in the
// field. Esc gives the focus back, after which ? opens the help.
func TestRadioBrowseTyping(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRadioRig(t)
		r.Press(keymap.Browse, keymap.NextFocus)

		_, top := r.Cell("╭─ Library")
		require.Equal(t, titleStyle(t, theme.Accent, theme.Surface), designtest.StyleAt(t, r.Rows()[top], "Library"),
			"the sidebar has the focus")

		r.Press(keymap.Search)
		require.Contains(t, frame(r.Rig), "│  / ▏", "the field types")
		assert.Equal(t, titleStyle(t, theme.TextMuted, theme.Surface), designtest.StyleAt(t, r.Rows()[top], "Library"),
			"the field takes the focus")
		assert.Equal(t, titleStyle(t, theme.Accent, theme.Background), designtest.StyleAt(t, r.Rows()[top], "Browse"),
			"the field takes the focus")

		for _, key := range []string{"q", "n", "5", "?", " "} {
			r.Update(r.Key(key))
		}

		r.Update(tea.PasteMsg{Content: "jazz"})
		assert.Contains(t, frame(r.Rig), "/ qn5? jazz", "the field holds what was typed and pasted")
		assert.NotContains(t, frame(r.Rig), "Keyboard shortcuts")
		assert.Equal(t, []string{radio.Title, browse.Title}, crumbs(r.Rig))

		quit := r.Update(r.Key("ctrl+c"))
		require.NotNil(t, quit, "ctrl+c still quits")
		assert.IsType(t, tea.QuitMsg{}, quit())

		r.Press(keymap.Esc)
		assert.Contains(t, frame(r.Rig), "/ qn5? jazz ")
		assert.NotContains(t, frame(r.Rig), "/ qn5? jazz▏")

		typed := r.Lines()
		r.Send(tea.PasteMsg{Content: "more"})
		assert.Equal(t, typed, r.Lines(), "a paste without the field in focus lands nowhere")

		r.Press("?")
		assert.Contains(t, frame(r.Rig), "Keyboard shortcuts")
	})
}

// TestRadioTypingElsewhere covers the search field's focus left behind when another view opens.
//
// The field takes no key there, so the help key opens the help. Back in the Radio view, the field
// still has the focus.
func TestRadioTypingElsewhere(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRadioRig(t)
		r.Press(keymap.Browse, keymap.Search)

		r.Click(r.Cell("◉ Albums"))
		require.Equal(t, []string{albums.Tab().Title}, crumbs(r.Rig))

		r.Press("?")
		assert.Contains(t, frame(r.Rig), "Keyboard shortcuts")

		r.Press("?", panelview.TabRadio.Key())
		assert.Contains(t, frame(r.Rig), "│  / ▏", "the field keeps its focus in the Radio view")
	})
}

// TestRadioButtonClicks covers the Radio panel's buttons doing what their keys do: Add station
// and Import opening their dialogs, and Browse opening Browse.
func TestRadioButtonClicks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newRadioRig(t)

		clickRadio(r.Rig, "+ Add station")
		assert.Contains(t, frame(r.Rig), "╭─ Add station ─")
		r.Press(keymap.Esc)

		clickRadio(r.Rig, "Import M3U/PLS")
		assert.Contains(t, frame(r.Rig), "╭─ Import M3U/PLS ─")
		r.Press(keymap.Esc)

		clickRadio(r.Rig, "Browse ›")
		assert.Equal(t, []string{radio.Title, browse.Title}, crumbs(r.Rig))
	})
}

// TestRadioZones covers the Radio view through the whole TUI with no station editor and no
// directory.
//
// A click selects a station, and the wheel moves the cursor. A double-click plays a station. The
// buttons are zones of their own and take clicks as their keys do, which open nothing here.
func TestRadioZones(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := radioRigModel(t, assembly.RadioOptions{Stations: nil, Listing: nil, Directory: nil, Picks: nil})

		require.False(t, onCursor(t, r, "NTS Radio 1"), "the cursor starts on the first station")
		clickRadio(r, "NTS Radio 1")
		assert.True(t, onCursor(t, r, "NTS Radio 1"), "a click selects the station")

		_, nts := r.Cell("NTS Radio 1")
		col, _ := r.Cell("NTS Radio 1")
		r.Send(tea.MouseWheelMsg{X: col, Y: nts, Button: tea.MouseWheelUp, Mod: 0})
		assert.False(t, onCursor(t, r, "NTS Radio 1"), "the wheel moves the cursor up a row")
		assert.True(t, cursorOnRow(t, r, nts-1))

		r.Ctrl.EXPECT().Play(mock.Anything, mock.MatchedBy(func(items []queue.Item) bool {
			return len(items) == 1 && items[0].Title == "SomaFM · Groove Salad"
		}), 0).Return(nil).Once()

		clickRadio(r, "SomaFM · Groove Salad")
		time.Sleep(100 * time.Millisecond)
		r.Click(r.Cell("SomaFM · Groove Salad"))

		for text, key := range map[string]string{"+ Add station": keymap.New, "Import": keymap.Import, "Browse": keymap.Browse} {
			col, row := r.Cell(text)
			zone, ok := r.Screen().Frame().Zones().At(col, row)
			require.True(t, ok, "%s is a zone", text)
			assert.Equal(t, radio.ButtonZone{Key: key}, zone.Tag, "%s does what its key does", text)
		}

		before := r.Lines()
		clickRadio(r, "+ Add station")
		assert.Equal(t, before, r.Lines(), "a TUI with no station editor opens no dialog")

		before = r.Lines()
		clickRadio(r, "Browse")
		assert.Equal(t, before, r.Lines(), "a TUI with no directory opens no dialog")
		assert.Equal(t, []string{radio.Title}, crumbs(r), "a TUI with no directory offers no Browse")
	})
}

// onCursor reports whether the first place text shows is drawn bold in the selection colors, as
// the station under the cursor is.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - text: the text.
//
// Returns:
//   - bool: whether the text is under the cursor.
func onCursor(t *testing.T, r *rig.Rig, text string) bool {
	t.Helper()

	_, row := r.Cell(text)

	return designtest.StyleAt(t, r.Rows()[row], text) == titleStyle(t, theme.SelectionFg, theme.SelectionBg)
}

// cursorOnRow reports whether the row's first cell inside the Radio panel is drawn in the selection
// colors, as the row under the cursor is.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - row: the row.
//
// Returns:
//   - bool: whether the cursor rests on the row.
func cursorOnRow(t *testing.T, r *rig.Rig, row int) bool {
	t.Helper()

	col, _ := r.Cell("NTS Radio 1")
	cursor := designtest.SGR(designtest.Palette(t).Style(theme.SelectionFg, theme.SelectionBg, true))

	return designtest.CellStyle(t, r.Rows()[row], col) == cursor
}

// TestPlayToast covers the toast of a playback error.
//
// A station that would not play shows an error toast with a timer. A track that would not play
// shows an error toast that stays.
func TestPlayToast(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: nil})
		r.Size(120, 36)
		r.Send(live.StateMsg(designtest.State()))

		st := radiotest.ScreenPlayback()

		station := st
		entry := queue.Entry{Item: stations.Item("Talk Radio Europe", "https://example.com/tre", "", 0), ID: 900}
		station.Queue = append(slices.Clone(st.Queue), entry)
		station.Err = &queue.PlayError{Err: errEditor, Op: "open", Title: entry.Item.Title, ID: entry.ID}

		stationTitle := ask.PlayTitle + " Talk Radio Europe"
		timer := r.Update(live.StateMsg(station))
		assert.NotNil(t, timer, "a station's error toast has a timer")
		require.Contains(t, frame(r), stationTitle)

		track := st
		track.Err = &queue.PlayError{Err: errEditor, Op: "open", Title: st.Queue[0].Item.Title, ID: st.Queue[0].ID}

		trackTitle := ask.PlayTitle + " " + st.Queue[0].Item.Title
		r.Send(live.StateMsg(track))
		assert.Contains(t, frame(r), stationTitle)
		assert.Contains(t, frame(r), trackTitle)

		r.Run(timer)
		assert.NotContains(t, frame(r), stationTitle, "a station's error toast clears")
		assert.Contains(t, frame(r), trackTitle)

		time.Sleep(time.Hour)
		assert.Contains(t, frame(r), trackTitle, "a track's error toast stays")
	})
}

// crumbs returns the breadcrumb the header shows after gofi, one name for each level.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - []string: the names, the open view's first.
func crumbs(r *rig.Rig) []string {
	header := strings.TrimSpace(r.Lines()[0])
	trail, _, _ := strings.Cut(strings.TrimPrefix(header, "gofi › "), "  ")

	return strings.Split(trail, " › ")
}

// clickRadio clicks the first cell of text in the frame and runs what the click starts.
//
// It waits a second first, so the click does not pair with the one before it as a double-click.
//
// Parameters:
//   - r: the rig.
//   - text: the text.
func clickRadio(r *rig.Rig, text string) {
	time.Sleep(time.Second)
	r.Click(r.Cell(text))
}

// frame returns the frame the TUI draws, as plain text.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - string: the frame.
func frame(r *rig.Rig) string {
	return r.Frame()
}

// titleStyle returns the escape sequence of a panel's title in the gofi dark theme.
//
// Parameters:
//   - t: the test.
//   - fg: the title's color.
//   - bg: the panel's ground.
//
// Returns:
//   - string: the escape sequence.
func titleStyle(t *testing.T, fg, bg theme.Token) string {
	t.Helper()

	return designtest.StyleCode(t, designtest.Palette(t).Style(fg, bg, true))
}
