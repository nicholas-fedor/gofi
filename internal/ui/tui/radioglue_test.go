// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/store"
	stationdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/station"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/stationimport"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radiobrowse"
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

	r.key(t, radio.AddStationKey)
	add, ok := r.m.view.dialog.(*stationdialog.Dialog)
	require.True(t, ok)
	assert.Equal(t, "Add station", add.Title())
	assert.Contains(t, r.screen(), "╭─ Add station ─")

	r.key(t, keymap.Esc)
	require.Nil(t, r.m.view.dialog)

	r.key(t, keymap.Down)
	r.key(t, radio.EditStationKey)
	edit, ok := r.m.view.dialog.(*stationdialog.Dialog)
	require.True(t, ok)
	assert.Equal(t, "Radio Paradise · Main Mix", edit.Name(), "e edits the station under the cursor")

	r.key(t, keymap.Esc)
	r.key(t, radio.ImportKey)
	imported, ok := r.m.view.dialog.(*stationimport.Dialog)
	require.True(t, ok)
	assert.True(t, imported.Known("KEXP 90.3"), "the stations listed are known to the import")
}

// TestRadioKeysWithoutEditor covers a model with no station editor and no directory: n, e and i
// ask for dialogs the model does not open but go no further, so n does not skip the track, and b
// offers no Browse.
func TestRadioKeysWithoutEditor(t *testing.T) {
	t.Parallel()

	m, _, _ := radioRigModel(t, RadioOptions{Stations: nil, Directory: nil, Picks: nil})

	for _, key := range []string{radio.AddStationKey, radio.EditStationKey, radio.ImportKey, radio.BrowseKey} {
		cmd, ok := m.radioKey(key)
		assert.True(t, ok, key)
		drain(t, m, cmd)
		assert.Nil(t, m.view.dialog, key)
	}

	assert.False(t, m.view.browse.Showing())
}

// TestRadioEditOnEmptyList covers e on a list with no station opening nothing.
func TestRadioEditOnEmptyList(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)
	r.lister.stations = nil
	drain(t, r.m, r.m.view.radio.Load())

	r.key(t, radio.EditStationKey)
	assert.Nil(t, r.m.view.dialog)
}

// TestRadioAddStationFlow covers the Add station dialog adding a station through the editor with
// its genre and country, and the Radio list loading the stations again.
func TestRadioAddStationFlow(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)

	r.key(t, radio.AddStationKey)
	r.typeText("NTS Radio 2")
	r.key(t, keymap.NextFocus)
	r.typeText("https://stream-relay-geo.ntslive.net/stream2")
	r.key(t, keymap.NextFocus)
	r.typeText("Eclectic")
	r.key(t, keymap.NextFocus)
	r.typeText("GB")

	r.lister.add(radio.Station{Name: "NTS Radio 2"})
	r.key(t, keymap.Enter)

	assert.Nil(t, r.m.view.dialog, "the dialog closes once the station is added")
	assert.Equal(t, []string{"NTS Radio 2=https://stream-relay-geo.ntslive.net/stream2"}, r.editor.Added)
	assert.Equal(t, stations.Details{Genre: "Eclectic", Country: "GB"}, r.editor.Details[0])
	assert.Len(t, r.m.view.radio.Stations(), len(radioBoardStations())+1, "the stations load again")
}

// TestRadioEditAndRemove covers the Edit station dialog saving a change under the station's old
// name, and its Remove button opening the remove dialog in its place, whose y removes the station
// and loads the stations again.
func TestRadioEditAndRemove(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)

	r.key(t, radio.EditStationKey)
	r.key(t, keymap.Backspace)
	r.key(t, keymap.Enter)
	r.key(t, keymap.Enter)
	assert.Nil(t, r.m.view.dialog)
	require.Len(t, r.editor.Updates, 1)
	assert.Equal(t, "SomaFM · Groove Salad", r.editor.Updates[0].Was)
	assert.Equal(t, "SomaFM · Groove Sala", r.editor.Updates[0].Change.Name)

	r.key(t, radio.EditStationKey)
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
		send(r.m, radiobrowse.AddedMsg{Err: tt.err, Name: "NTS Radio 1"})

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
	assert.Empty(t, r.dir.Asked(), "nothing reaches the directory before Browse opens")

	r.key(t, radio.BrowseKey)
	require.True(t, r.m.view.browse.Showing())
	assert.Equal(t, []string{titleOf(tabRadio), radiobrowse.Title}, crumbsOf(&r.m.view))
	assert.Contains(t, r.screen(), "gofi › Radio › Browse")
	assert.Contains(t, r.screen(), "Browse 100+ stations", "the first page leaves the end unknown")
	assert.Contains(t, r.screen(), "1–22 of 100+")

	asked := len(r.dir.Asked())
	require.Positive(t, asked)

	r.key(t, keymap.Esc)
	assert.False(t, r.m.view.browse.Showing())
	assert.Equal(t, []string{titleOf(tabRadio)}, crumbsOf(&r.m.view))
	assert.Contains(t, r.screen(), "Radio 9 stations")

	r.key(t, radio.BrowseKey)
	assert.True(t, r.m.view.browse.Showing())
	assert.Len(t, r.dir.Asked(), asked, "Browse keeps its stations")

	r.key(t, "2")
	assert.Equal(t, []string{titleOf(tabAlbums)}, crumbsOf(&r.m.view), "the breadcrumb follows the open view")
}

// TestRadioBrowseTyping covers the search field taking every key but ctrl+c while it has focus:
// the playback and view keys type, ? types rather than opening the help, a paste lands in the
// field, and esc gives the focus back, after which ? opens the help.
func TestRadioBrowseTyping(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)
	r.key(t, radio.BrowseKey)
	r.m.view.focus = focusSidebar

	r.key(t, radiobrowse.SearchKey)
	require.True(t, r.m.view.browse.Typing())
	assert.Equal(t, focusMain, r.m.view.focus, "the field takes the focus")

	for _, key := range []string{"q", "n", "5", "?", " "} {
		send(r.m, keyRune([]rune(key)[0]))
	}

	send(r.m, tea.PasteMsg{Content: "jazz"})
	assert.Contains(t, r.screen(), "/ qn5? jazz", "the field holds what was typed and pasted")
	assert.False(t, r.m.view.help.Open)
	assert.True(t, r.m.view.browse.Showing())

	quit := send(r.m, ctrlKey('c'))
	require.NotNil(t, quit, "ctrl+c still quits")
	assert.IsType(t, tea.QuitMsg{}, quit())

	r.key(t, keymap.Esc)
	assert.False(t, r.m.view.browse.Typing())
	assert.Nil(t, r.m.radioPaste("more"), "a paste without the field in focus lands nowhere")

	r.key(t, "?")
	assert.True(t, r.m.view.help.Open)
}

// TestRadioTypingElsewhere covers the search field's focus left behind when another view opens:
// it takes no key there, and the help key opens the help.
func TestRadioTypingElsewhere(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)
	r.key(t, radio.BrowseKey)
	r.key(t, radiobrowse.SearchKey)

	r.m.view.tab = tabAlbums

	assert.False(t, r.m.radioTyping())
	r.key(t, "?")
	assert.True(t, r.m.view.help.Open)
}

// TestRadioStateNil covers the helpers that the views of other boards call on a Browse that was
// never made.
func TestRadioStateNil(t *testing.T) {
	t.Parallel()

	var none *radiobrowse.State

	assert.False(t, none.Showing())
	assert.False(t, none.Typing())
	assert.False(t, none.Picking())
	none.ClosePicker()

	vw := view{tabs: tabSpecs(), tab: tabRadio, radio: nil, browse: nil}
	assert.Nil(t, radioCrumbs(&vw))
	assert.NotContains(t, strings.Join(crumbsOf(&vw), " "), radiobrowse.Title)
}

// TestRadioButtonClicks covers the Radio panel's buttons doing what their keys do: Add station
// and Import opening their dialogs, and Browse opening Browse.
func TestRadioButtonClicks(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)

	clickRadio(t, r, radio.ButtonZone{Key: radio.AddStationKey})
	assert.IsType(t, &stationdialog.Dialog{}, r.m.view.dialog)
	r.key(t, keymap.Esc)

	clickRadio(t, r, radio.ButtonZone{Key: radio.ImportKey})
	assert.IsType(t, &stationimport.Dialog{}, r.m.view.dialog)
	r.key(t, keymap.Esc)

	clickRadio(t, r, radio.ButtonZone{Key: radio.BrowseKey})
	assert.True(t, r.m.view.browse.Showing())
}

// TestRadioZones covers the Radio view: a click selects a station, the wheel moves the cursor, a
// double-click plays a station, and the buttons take clicks as their keys do, which open nothing
// in a model with no station editor and no directory.
func TestRadioZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	lister := &fakeRadioLister{stations: radioBoardStations(), mu: sync.Mutex{}}
	r.m.view.radio = newRadioView(r.m, lister.list)
	drain(t, r.m, send(r.m, tea.WindowSizeMsg{Width: 120, Height: 36}))
	r.clickText(t, "◎ Radio", 0)

	r.clickText(t, "NTS Radio 1", 0)
	assert.Equal(t, 2, r.m.view.radio.Cursor())

	col, row := r.cellOf(t, "NTS Radio 1", 0)
	r.wheel(t, col, row, tea.MouseWheelUp)
	assert.Equal(t, 1, r.m.view.radio.Cursor())

	r.ctrl.EXPECT().Play(mock.Anything, mock.MatchedBy(func(items []playback.Item) bool {
		return len(items) == 1 && items[0].Title == "SomaFM · Groove Salad"
	}), 0).Return(nil).Once()

	col, row = r.cellOf(t, "SomaFM · Groove Salad", 0)
	r.doubleClick(t, col, row)

	col, row = r.cellOf(t, "+ Add station", 0)
	assert.Equal(t, radio.ButtonZone{Key: radio.AddStationKey}, r.tagAt(col, row))
	drain(t, r.m, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
	assert.Nil(t, r.m.view.dialog, "a model with no station editor opens no dialog")

	col, row = r.cellOf(t, "Import", 0)
	assert.Equal(t, radio.ButtonZone{Key: radio.ImportKey}, r.tagAt(col, row))

	col, row = r.cellOf(t, "Browse", 0)
	assert.Equal(t, radio.ButtonZone{Key: radio.BrowseKey}, r.tagAt(col, row))
	drain(t, r.m, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
	assert.Nil(t, r.m.view.dialog, "a model with no station editor opens no dialog")
	assert.False(t, r.m.view.browse.Showing(), "a model with no directory offers no Browse")
}

// TestRadioRows covers the stored stations becoming the Radio view's rows, the favorites first
// and then the others by name, with the details the user gave and the stream reported filled
// in, the rest blank, and the decoder following the codec and whether ffmpeg is installed. A
// closed store or a favorites query that fails fails the listing, and no listing lists nothing.
func TestRadioRows(t *testing.T) {
	t.Parallel()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	list := radioRows(&modelOptions{Radio: RadioOptions{Listing: stations.NewLibrary(db)}})

	none, err := list(t.Context())
	require.NoError(t, err)
	assert.Empty(t, none)

	_, err = stations.NewLibrary(db).AddStation(t.Context(), "KEXP 90.3", "https://kexp.example/stream", stations.Details{Genre: "Indie / alternative", Country: "us"})
	require.NoError(t, err)

	_, err = stations.NewLibrary(db).AddStation(t.Context(), "FIP", "https://fip.example/stream.mp3", stations.Details{})
	require.NoError(t, err)

	paradise, err := stations.NewLibrary(db).AddStation(t.Context(), "Radio Paradise", "https://rp.example/flac", stations.Details{})
	require.NoError(t, err)

	require.NoError(t, stations.Fill(t.Context(), db, "https://kexp.example/stream", media.Live{
		Name: "KEXP", Genre: "Eclectic", Description: "Where the music matters",
		Format: media.Format{Codec: "AAC", BitDepth: 0, SampleRate: 0, Bitrate: 160}, Variable: false, ICY: true,
	}))
	require.NoError(t, stations.Fill(t.Context(), db, "https://rp.example/flac", media.Live{
		Name: "", Genre: "", Description: "",
		Format: media.Format{Codec: "FLAC", BitDepth: 0, SampleRate: 0, Bitrate: 900}, Variable: true, ICY: false,
	}))

	rows, err := list(t.Context())
	require.NoError(t, err)

	for i := range rows {
		assert.Positive(t, rows[i].ID, "a station keeps its ID")

		rows[i].ID = 0
	}

	assert.Equal(t, []radio.Station{
		{
			Name: "FIP", URL: "https://fip.example/stream.mp3", Genre: "", Codec: "", Country: "", Kbps: 0,
			Decoder: ffmpeg.SupportUnknown, Variable: false,
		},
		{
			Name: "KEXP 90.3", URL: "https://kexp.example/stream", Genre: "Indie / alternative", Codec: "AAC",
			Country: "US", Kbps: 160, Decoder: ffmpeg.SupportNeedsFFmpeg, Variable: false,
		},
		{
			Name: "Radio Paradise", URL: "https://rp.example/flac", Genre: "", Codec: "FLAC", Country: "", Kbps: 900,
			Decoder: ffmpeg.SupportNative, Variable: true,
		},
	}, rows, "the user's genre stays over the stream's, and AAC needs ffmpeg without it")

	withFFmpeg, err := radioRows(&modelOptions{
		Radio: RadioOptions{Listing: stations.NewLibrary(db)}, FFmpeg: &ffmpeg.Decoder{},
	})(t.Context())
	require.NoError(t, err)
	require.Len(t, withFFmpeg, len(rows))
	assert.Equal(t, ffmpeg.SupportFFmpeg, withFFmpeg[1].Decoder, "ffmpeg decodes AAC once it is installed")

	favs := favorites.NewLibrary(db)
	fav := favorites.FromStation(&paradise)
	_, err = favs.Add(t.Context(), &fav)
	require.NoError(t, err)

	marked, err := radioRows(&modelOptions{Radio: RadioOptions{Listing: stations.NewLibrary(db)}, Favorites: favs})(
		t.Context(),
	)
	require.NoError(t, err)
	require.Len(t, marked, 3)
	assert.Equal(t, "Radio Paradise", marked[0].Name, "the favorite station lists first")
	assert.True(t, marked[0].Favorite)
	assert.False(t, marked[1].Favorite)

	gone, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gone.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	broken := favorites.NewLibrary(gone)
	require.NoError(t, gone.Close())

	_, err = radioRows(&modelOptions{Radio: RadioOptions{Listing: stations.NewLibrary(db)}, Favorites: broken})(
		t.Context(),
	)
	require.Error(t, err, "a favorites query that fails fails the listing")

	require.NoError(t, db.Close())

	_, err = list(t.Context())
	require.Error(t, err, "a closed store fails the listing")

	rows, err = radioRows(&modelOptions{})(t.Context())
	require.NoError(t, err)
	assert.Empty(t, rows, "a model without a listing lists no stations")
}

// TestPlayToast covers the toast of a playback error: a station that would not play shows an
// error toast with a timer and is marked in the Radio view, and a track that would not play
// shows an error toast that stays.
func TestPlayToast(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t, "dark")
	st := radioScreenPlayback()

	station := st
	entry := playback.Entry{Item: stations.Item("Talk Radio Europe", "https://example.com/tre", "", 0), ID: 900}
	station.Queue = append(slices.Clone(st.Queue), entry)
	station.Err = &playback.PlayError{Err: errEditor, Op: "open", Title: entry.Item.Title, ID: entry.ID}

	m.setState(&station)
	assert.Equal(t, map[string]bool{entry.Item.Ref: true}, m.view.radio.FailedStreams())
	assert.NotNil(t, m.playToast(&station), "a station's error toast has a timer")

	track := st
	track.Err = &playback.PlayError{Err: errEditor, Op: "open", Title: st.Queue[0].Item.Title, ID: st.Queue[0].ID}
	assert.Nil(t, m.playToast(&track), "a track's error toast stays")

	shown := m.view.toasts.Shown()
	require.Len(t, shown, 2)
	assert.Equal(t, toast.PlayTitle+" Talk Radio Europe", shown[0].Title)
	assert.False(t, shown[0].Expires.IsZero())
	assert.True(t, shown[1].Expires.IsZero())
}
