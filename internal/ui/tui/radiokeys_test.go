// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// errEditor stands in for a station the editor refuses.
var errEditor = errors.New("the station editor refused")

// TestRadioKeysOpenDialogs covers n, e and i opening the Add station, Edit station and Import
// dialogs over the Radio view, e on the station under the cursor, and the dialogs' esc closing
// them.
func TestRadioKeysOpenDialogs(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)

	r.key(t, radioNewKey)
	add, ok := r.m.view.dialog.(*stationDialog)
	require.True(t, ok)
	assert.Equal(t, addStationCopy, add.title())
	assert.Contains(t, r.screen(), "╭─ Add station ─")

	r.key(t, keymap.Esc)
	require.Nil(t, r.m.view.dialog)

	r.key(t, keymap.Down)
	r.key(t, radioEditKey)
	edit, ok := r.m.view.dialog.(*stationDialog)
	require.True(t, ok)
	assert.Equal(t, "Radio Paradise · Main Mix", edit.name.Text(), "e edits the station under the cursor")

	r.key(t, keymap.Esc)
	r.key(t, radioImportKey)
	imported, ok := r.m.view.dialog.(*importDialog)
	require.True(t, ok)
	assert.True(t, imported.known["KEXP 90.3"], "the stations listed are known to the import")
}

// TestRadioKeysWithoutEditor covers a model with no station editor and no directory: n, e and i
// open nothing but go no further, so n does not skip the track, and b offers no Browse.
func TestRadioKeysWithoutEditor(t *testing.T) {
	t.Parallel()

	m, _, _ := radioRigModel(t, RadioOptions{Stations: nil, Directory: nil, Picks: nil})

	for _, key := range []string{radioNewKey, radioEditKey, radioImportKey, radioBrowseKey} {
		cmd, ok := m.radioKey(key)
		assert.True(t, ok, key)
		assert.Nil(t, cmd, key)
		assert.Nil(t, m.view.dialog, key)
	}

	assert.False(t, m.view.radio.browsing())
}

// TestRadioEditOnEmptyList covers e on a list with no station opening nothing.
func TestRadioEditOnEmptyList(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)
	r.m.view.radio.land(&radioStationsMsg{err: nil, stations: nil})

	r.key(t, radioEditKey)
	assert.Nil(t, r.m.view.dialog)
}

// TestRadioAddStationFlow covers the Add station dialog adding a station through the editor with
// its genre and country, and the Radio list loading the stations again.
func TestRadioAddStationFlow(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)

	r.key(t, radioNewKey)
	r.typeText("NTS Radio 2")
	r.key(t, keymap.NextFocus)
	r.typeText("https://stream-relay-geo.ntslive.net/stream2")
	r.key(t, keymap.NextFocus)
	r.typeText("Eclectic")
	r.key(t, keymap.NextFocus)
	r.typeText("GB")

	r.lister.stations = append(r.lister.stations, radioStation{name: "NTS Radio 2"})
	r.key(t, keymap.Enter)

	assert.Nil(t, r.m.view.dialog, "the dialog closes once the station is added")
	assert.Equal(t, []string{"NTS Radio 2=https://stream-relay-geo.ntslive.net/stream2"}, r.editor.added)
	assert.Equal(t, stations.Details{Genre: "Eclectic", Country: "GB"}, r.editor.details[0])
	assert.Len(t, r.m.view.radio.stations, len(radioBoardStations())+1, "the stations load again")
}

// TestRadioEditAndRemove covers the Edit station dialog saving a change under the station's old
// name, and its Remove button opening the remove dialog in its place, whose y removes the station
// and loads the stations again.
func TestRadioEditAndRemove(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)

	r.key(t, radioEditKey)
	r.key(t, keymap.Backspace)
	r.key(t, keymap.Enter)
	r.key(t, keymap.Enter)
	assert.Nil(t, r.m.view.dialog)
	require.Len(t, r.editor.updates, 1)
	assert.Equal(t, "SomaFM · Groove Salad", r.editor.updates[0].was)
	assert.Equal(t, "SomaFM · Groove Sala", r.editor.updates[0].change.Name)

	r.key(t, radioEditKey)
	d, ok := r.m.view.dialog.(*stationDialog)
	require.True(t, ok)

	click, _ := r.m.dialogClick(dialog.ControlZone{Index: stationFields})
	drain(t, r.m, click)
	confirm, ok := r.m.view.dialog.(*stationRemoveDialog)
	require.True(t, ok, "Remove asks first")
	assert.Equal(t, d.station, confirm.station)
	assert.Contains(t, r.screen(), "Remove SomaFM · Groove Salad")

	r.key(t, "y")
	assert.Nil(t, r.m.view.dialog)
	assert.Equal(t, []string{"SomaFM · Groove Salad"}, r.editor.removed)
}

// TestRadioRemoveFailure covers a removal the editor refuses: the error toast names the failure
// and the stations load again.
func TestRadioRemoveFailure(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)
	r.editor.removeErr = errEditor

	cmd, ok := r.m.radioOutcome(stationRemovedMsg{err: errEditor, name: "FIP"})
	require.True(t, ok)
	assert.NotNil(t, cmd)

	// The toast's timer is left unrun, so the toast stays.
	require.NotEmpty(t, r.m.view.toasts.Shown())
	assert.Equal(t, toastRemoveTitle, r.m.view.toasts.Shown()[0].Title)
}

// TestRadioOutcomes covers the outcomes the Radio view takes whatever dialog shows: a failed
// save, logged and changing nothing, a save and an import, which load the stations again, an
// import that added nothing, and a message that is none of them.
func TestRadioOutcomes(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)

	cmd, ok := r.m.radioOutcome(stationSavedMsg{err: errEditor, owner: nil, gen: 0})
	assert.True(t, ok)
	assert.Nil(t, cmd)

	cmd, ok = r.m.radioOutcome(stationSavedMsg{err: nil, owner: nil, gen: 0})
	assert.True(t, ok)
	assert.NotNil(t, cmd)

	cmd, ok = r.m.radioOutcome(stationsImportedMsg{err: nil, owner: nil, tally: stations.Tally{Added: 4}, gen: 0})
	assert.True(t, ok)
	assert.NotNil(t, cmd)
	require.NotEmpty(t, r.m.view.toasts.Shown())
	assert.Equal(t, toastImportedTitle, r.m.view.toasts.Shown()[len(r.m.view.toasts.Shown())-1].Title)
	assert.Equal(t, "4 stations added", r.m.view.toasts.Shown()[len(r.m.view.toasts.Shown())-1].Body)

	cmd, ok = r.m.radioOutcome(stationsImportedMsg{err: errEditor, owner: nil, tally: stations.Tally{}, gen: 0})
	assert.True(t, ok)
	assert.Nil(t, cmd, "an import that added nothing lists nothing again")

	_, ok = r.m.radioOutcome(stateMsg{})
	assert.False(t, ok)
}

// TestRadioBrowseAdded covers the outcome of Browse's add: a station added loads the stations
// again and says so, one the stations hold already says that, and another failure is toasted
// as an error.
func TestRadioBrowseAdded(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)

	// tests lists an outcome and the title of the toast it shows.
	tests := []struct {
		err   error
		title string
	}{
		{nil, toastStationAddedTitle},
		{stations.ErrExists, toastStationKnownTitle},
		{errEditor, toastStationAddTitle},
	}

	for _, tt := range tests {
		// The toast's timer is left unrun, so the toast stays.
		send(r.m, browseAddedMsg{err: tt.err, name: "NTS Radio 1"})

		shown := r.m.view.toasts.Shown()
		require.NotEmpty(t, shown)
		assert.Equal(t, tt.title, shown[len(shown)-1].Title)
	}
}

// TestRadioBrowseOpens covers b opening Browse in the Radio list's place, its first query asked
// only then, the breadcrumb naming it, esc going back to the list, and b again keeping the
// stations found without asking the directory again.
func TestRadioBrowseOpens(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)
	assert.Empty(t, r.dir.asked(), "nothing reaches the directory before Browse opens")

	r.key(t, radioBrowseKey)
	require.True(t, r.m.view.radio.browsing())
	assert.Equal(t, []string{tabRadio.title(), browseTitle}, crumbsOf(&r.m.view))
	assert.Contains(t, r.screen(), "gofi › Radio › Browse")
	assert.Contains(t, r.screen(), "Browse 100+ stations", "the first page leaves the end unknown")
	assert.Contains(t, r.screen(), "1–22 of 100+")

	asked := len(r.dir.asked())
	require.Positive(t, asked)

	r.key(t, keymap.Esc)
	assert.False(t, r.m.view.radio.browsing())
	assert.Equal(t, []string{tabRadio.title()}, crumbsOf(&r.m.view))
	assert.Contains(t, r.screen(), "Radio 9 stations")

	r.key(t, radioBrowseKey)
	assert.True(t, r.m.view.radio.browsing())
	assert.Len(t, r.dir.asked(), asked, "Browse keeps its stations")

	r.key(t, "2")
	assert.Equal(t, []string{tabAlbums.title()}, crumbsOf(&r.m.view), "the breadcrumb follows the open view")
}

// TestRadioBrowseTyping covers the search field taking every key but ctrl+c while it has focus:
// the playback and view keys type, ? types rather than opening the help, a paste lands in the
// field, and esc gives the focus back, after which ? opens the help.
func TestRadioBrowseTyping(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)
	r.key(t, radioBrowseKey)
	r.m.view.focus = focusSidebar

	r.key(t, browseSearchKey)
	require.True(t, r.m.view.radio.typing())
	assert.Equal(t, focusMain, r.m.view.focus, "the field takes the focus")

	for _, key := range []string{"q", "n", "5", "?", " "} {
		send(r.m, keyRune([]rune(key)[0]))
	}

	send(r.m, tea.PasteMsg{Content: "jazz"})
	assert.Equal(t, "qn5? jazz", r.m.view.radio.browse.query.Text())
	assert.False(t, r.m.view.help.Open)
	assert.True(t, r.m.view.radio.browsing())

	quit := send(r.m, ctrlKey('c'))
	require.NotNil(t, quit, "ctrl+c still quits")
	assert.IsType(t, tea.QuitMsg{}, quit())

	r.key(t, keymap.Esc)
	assert.False(t, r.m.view.radio.typing())
	assert.Nil(t, r.m.radioPaste("more"), "a paste without the field in focus lands nowhere")

	r.key(t, "?")
	assert.True(t, r.m.view.help.Open)
}

// TestRadioTypingElsewhere covers the search field's focus left behind when another view opens:
// it takes no key there, and the help key opens the help.
func TestRadioTypingElsewhere(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)
	r.key(t, radioBrowseKey)
	r.key(t, browseSearchKey)

	r.m.view.tab = tabAlbums

	assert.False(t, r.m.radioTyping())
	r.key(t, "?")
	assert.True(t, r.m.view.help.Open)
}

// TestRadioStateNil covers the helpers that the views of other boards call on a Radio view that
// was never made.
func TestRadioStateNil(t *testing.T) {
	t.Parallel()

	var none *radioState

	assert.False(t, none.browsing())
	assert.False(t, none.typing())
	assert.False(t, none.picking())
	none.closePicker()

	vw := view{tab: tabRadio, radio: nil}
	assert.Nil(t, radioCrumbs(&vw))
	assert.NotContains(t, strings.Join(crumbsOf(&vw), " "), browseTitle)
}
