// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	stationdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/station"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/stationimport"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio"

	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// errEditor stands in for a station the editor refuses.
var errEditor = errors.New("the station editor refused")

// TestRadioKeysOpenDialogs covers n, e and i opening the Add station, Edit station and Import
// dialogs over the Radio view. e opens on the station under the cursor. The dialogs' esc closes
// them.
func TestRadioKeysOpenDialogs(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)

	r.key(t, keymap.New)
	add, ok := r.m.view.dialog.(*stationdialog.Dialog)
	require.True(t, ok)
	assert.Equal(t, "Add station", add.Title())
	assert.Contains(t, r.screen(), "╭─ Add station ─")

	r.key(t, keymap.Esc)
	require.Nil(t, r.m.view.dialog)

	r.key(t, keymap.Down)
	r.key(t, keymap.Edit)
	edit, ok := r.m.view.dialog.(*stationdialog.Dialog)
	require.True(t, ok)
	assert.Equal(t, "Radio Paradise · Main Mix", edit.Name(), "e edits the station under the cursor")

	r.key(t, keymap.Esc)
	r.key(t, keymap.Import)
	imported, ok := r.m.view.dialog.(*stationimport.Dialog)
	require.True(t, ok)
	assert.True(t, imported.Known("KEXP 90.3"), "the stations listed are known to the import")
}

// TestRadioKeysWithoutEditor covers a model with no station editor and no directory. n, e and i ask
// for dialogs the model does not open but go no further, so n does not skip the track. b offers no
// Browse.
func TestRadioKeysWithoutEditor(t *testing.T) {
	t.Parallel()

	m, _, _ := radioRigModel(t, RadioOptions{Stations: nil, Directory: nil, Picks: nil})

	for _, key := range []string{keymap.New, keymap.Edit, keymap.Import, keymap.Browse} {
		cmd, ok := m.view.radio.Key(key, "")
		assert.True(t, ok, key)
		drain(t, m, cmd)
		assert.Nil(t, m.view.dialog, key)
	}

	assert.False(t, m.view.radio.Browsing())
}

// TestRadioEditOnEmptyList covers e on a list with no station opening nothing.
func TestRadioEditOnEmptyList(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)
	r.lister.stations = nil
	drain(t, r.m, r.m.view.radio.Load())

	r.key(t, keymap.Edit)
	assert.Nil(t, r.m.view.dialog)
}

// TestRadioAddStationFlow covers the Add station dialog adding a station through the editor with
// its genre and country, and the Radio list loading the stations again.
func TestRadioAddStationFlow(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)

	r.key(t, keymap.New)
	r.typeText("NTS Radio 2")
	r.key(t, keymap.NextFocus)
	r.typeText("https://stream-relay-geo.ntslive.net/stream2")
	r.key(t, keymap.NextFocus)
	r.typeText("Eclectic")
	r.key(t, keymap.NextFocus)
	r.typeText("GB")

	r.lister.add(&stations.Station{Name: "NTS Radio 2", ID: 99})
	r.key(t, keymap.Enter)

	assert.Nil(t, r.m.view.dialog, "the dialog closes once the station is added")
	assert.Equal(t, []string{"NTS Radio 2=https://stream-relay-geo.ntslive.net/stream2"}, r.editor.Added)
	assert.Equal(t, stations.Details{Genre: "Eclectic", Country: "GB"}, r.editor.Details[0])
	assert.Len(t, r.m.view.radio.Stations(), len(radiotest.BoardStations())+1, "the stations load again")
}

// TestRadioEditAndRemove covers the Edit station dialog saving a change under the station's old
// name. Its Remove button opens the remove dialog in its place, whose y removes the station and
// loads the stations again.
func TestRadioEditAndRemove(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)

	r.key(t, keymap.Edit)
	r.key(t, keymap.Backspace)
	r.key(t, keymap.Enter)
	r.key(t, keymap.Enter)
	assert.Nil(t, r.m.view.dialog)
	require.Len(t, r.editor.Updates, 1)
	assert.Equal(t, "SomaFM · Groove Salad", r.editor.Updates[0].Was)
	assert.Equal(t, "SomaFM · Groove Sala", r.editor.Updates[0].Change.Name)

	r.key(t, keymap.Edit)
	d, ok := r.m.view.dialog.(*stationdialog.Dialog)
	require.True(t, ok)

	click, _ := r.m.dialogClick(dialog.ControlZone{Index: stationdialog.Fields})
	drain(t, r.m, click)
	confirm, ok := r.m.view.dialog.(*stationdialog.RemoveDialog)
	require.True(t, ok, "Remove asks first")
	assert.Equal(t, d.Station(), confirm.Station())
	assert.Contains(t, r.screen(), "Remove SomaFM · Groove Salad")

	r.key(t, "y")
	assert.Nil(t, r.m.view.dialog)
	assert.Equal(t, []string{"SomaFM · Groove Salad"}, r.editor.Removed)
}

// TestRadioBrowseOpens covers b opening Browse in the Radio list's place, with Browse's first query
// asked only then. The breadcrumb names Browse. Esc goes back to the list. b again keeps the
// stations found without asking the directory again.
func TestRadioBrowseOpens(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)
	assert.Empty(t, r.dir.Asked(), "nothing reaches the directory before Browse opens")

	r.key(t, keymap.Browse)
	require.True(t, r.m.view.radio.Browsing())
	assert.Equal(t, []string{titleOf(panelview.TabRadio), browse.Title}, crumbsOf(&r.m.view))
	assert.Contains(t, r.screen(), "gofi › Radio › Browse")
	assert.Contains(t, r.screen(), "Browse 100+ stations", "the first page leaves the end unknown")
	assert.Contains(t, r.screen(), "1–22 of 100+")

	asked := len(r.dir.Asked())
	require.Positive(t, asked)

	r.key(t, keymap.Esc)
	assert.False(t, r.m.view.radio.Browsing())
	assert.Equal(t, []string{titleOf(panelview.TabRadio)}, crumbsOf(&r.m.view))
	assert.Contains(t, r.screen(), "Radio 9 stations")

	r.key(t, keymap.Browse)
	assert.True(t, r.m.view.radio.Browsing())
	assert.Len(t, r.dir.Asked(), asked, "Browse keeps its stations")

	r.key(t, "2")
	assert.Equal(t, []string{titleOf(panelview.TabAlbums)}, crumbsOf(&r.m.view), "the breadcrumb follows the open view")
}

// TestRadioBrowseTyping covers the search field taking every key but ctrl+c while it has focus. The
// playback and view keys type. ? types rather than opening the help. A paste lands in the field.
// Esc gives the focus back, after which ? opens the help.
func TestRadioBrowseTyping(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)
	r.key(t, keymap.Browse)
	r.m.view.focus = focusSidebar

	r.key(t, keymap.Search)
	require.True(t, r.m.view.radio.Typing())
	assert.Equal(t, focusMain, r.m.view.focus, "the field takes the focus")

	for _, key := range []string{"q", "n", "5", "?", " "} {
		send(r.m, keyRune([]rune(key)[0]))
	}

	send(r.m, tea.PasteMsg{Content: "jazz"})
	assert.Contains(t, r.screen(), "/ qn5? jazz", "the field holds what was typed and pasted")
	assert.False(t, r.m.view.help.Open)
	assert.True(t, r.m.view.radio.Browsing())

	quit := send(r.m, ctrlKey('c'))
	require.NotNil(t, quit, "ctrl+c still quits")
	assert.IsType(t, tea.QuitMsg{}, quit())

	r.key(t, keymap.Esc)
	assert.False(t, r.m.view.radio.Typing())
	_, typed := r.m.typed(tea.PasteMsg{Content: "more"})
	assert.False(t, typed, "a paste without the field in focus lands nowhere")

	r.key(t, "?")
	assert.True(t, r.m.view.help.Open)
}

// TestRadioTypingElsewhere covers the search field's focus left behind when another view opens:
// it takes no key there, and the help key opens the help.
func TestRadioTypingElsewhere(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)
	r.key(t, keymap.Browse)
	r.key(t, keymap.Search)

	r.m.view.tab = panelview.TabAlbums

	assert.Nil(t, r.m.view.typingPart(layout.For(r.m.width, r.m.height)))
	r.key(t, "?")
	assert.True(t, r.m.view.help.Open)
}

// TestRadioButtonClicks covers the Radio panel's buttons doing what their keys do: Add station
// and Import opening their dialogs, and Browse opening Browse.
func TestRadioButtonClicks(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)

	clickRadio(t, r, radio.ButtonZone{Key: keymap.New})
	assert.IsType(t, &stationdialog.Dialog{}, r.m.view.dialog)
	r.key(t, keymap.Esc)

	clickRadio(t, r, radio.ButtonZone{Key: keymap.Import})
	assert.IsType(t, &stationimport.Dialog{}, r.m.view.dialog)
	r.key(t, keymap.Esc)

	clickRadio(t, r, radio.ButtonZone{Key: keymap.Browse})
	assert.True(t, r.m.view.radio.Browsing())
}

// TestRadioZones covers the Radio view. A click selects a station, and the wheel moves the cursor.
// A double-click plays a station. The buttons take clicks as their keys do. They open nothing in a
// model with no station editor and no directory.
func TestRadioZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	useRadio(r.m, radioBoardLister())
	drain(t, r.m, send(r.m, tea.WindowSizeMsg{Width: 120, Height: 36}))
	r.clickText(t, "◎ Radio", 0)

	r.clickText(t, "NTS Radio 1", 0)
	assert.Equal(t, 2, r.m.view.radio.Cursor())

	col, row := r.cellOf(t, "NTS Radio 1", 0)
	r.wheel(t, col, row, tea.MouseWheelUp)
	assert.Equal(t, 1, r.m.view.radio.Cursor())

	r.ctrl.EXPECT().Play(mock.Anything, mock.MatchedBy(func(items []queue.Item) bool {
		return len(items) == 1 && items[0].Title == "SomaFM · Groove Salad"
	}), 0).Return(nil).Once()

	col, row = r.cellOf(t, "SomaFM · Groove Salad", 0)
	r.doubleClick(t, col, row)

	col, row = r.cellOf(t, "+ Add station", 0)
	assert.Equal(t, radio.ButtonZone{Key: keymap.New}, r.tagAt(col, row))
	drain(t, r.m, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
	assert.Nil(t, r.m.view.dialog, "a model with no station editor opens no dialog")

	col, row = r.cellOf(t, "Import", 0)
	assert.Equal(t, radio.ButtonZone{Key: keymap.Import}, r.tagAt(col, row))

	col, row = r.cellOf(t, "Browse", 0)
	assert.Equal(t, radio.ButtonZone{Key: keymap.Browse}, r.tagAt(col, row))
	drain(t, r.m, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
	assert.Nil(t, r.m.view.dialog, "a model with no station editor opens no dialog")
	assert.False(t, r.m.view.radio.Browsing(), "a model with no directory offers no Browse")
}

// TestPlayToast covers the toast of a playback error. A station that would not play shows an error
// toast with a timer. A track that would not play shows an error
// toast that stays.
func TestPlayToast(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t, "dark")
	st := radioScreenPlayback()

	station := st
	entry := queue.Entry{Item: stations.Item("Talk Radio Europe", "https://example.com/tre", "", 0), ID: 900}
	station.Queue = append(slices.Clone(st.Queue), entry)
	station.Err = &queue.PlayError{Err: errEditor, Op: "open", Title: entry.Item.Title, ID: entry.ID}

	m.setState(&station)
	assert.NotNil(t, m.playToast(&station), "a station's error toast has a timer")

	track := st
	track.Err = &queue.PlayError{Err: errEditor, Op: "open", Title: st.Queue[0].Item.Title, ID: st.Queue[0].ID}
	assert.Nil(t, m.playToast(&track), "a track's error toast stays")

	shown := m.view.toasts.Shown()
	require.Len(t, shown, 2)
	assert.Equal(t, ask.PlayTitle+" Talk Radio Europe", shown[0].Title)
	assert.False(t, shown[0].Expires.IsZero())
	assert.True(t, shown[1].Expires.IsZero())
}
