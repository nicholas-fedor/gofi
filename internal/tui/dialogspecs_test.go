// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	accountdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	confirmdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/confirm"
	folderdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/folder"
	lastfmdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/lastfm"
	listenbrainzdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/playlistname"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	stationdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/station"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/stationimport"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
	welcomedialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/welcome"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// TestDialogAsk covers the dialog specs taking only the asks they answer: a message no view
// asks a dialog with is left to the other parts.
func TestDialogAsk(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t, "dark")

	cmd, ok := m.dialogAsk(tea.KeyPressMsg{})
	assert.False(t, ok)
	assert.Nil(t, cmd)
	assert.Nil(t, m.view.dialog)
}

// TestOpenFolderDialog covers the Add folder dialog over the Settings view adding a folder under ~.
// The music folders setting expands the folder and keeps it once it names a folder that is there,
// and the dialog closes.
func TestOpenFolderDialog(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(xdg.Home, "music-"+t.Name())
	require.NoError(t, os.MkdirAll(folder, 0o700))
	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	m, cfg := settingsModel(t, nil)

	update(m, panel.AddFolderMsg{Keep: m.view.settings.AddFolder})
	require.IsType(t, &folderdialog.Dialog{}, m.view.dialog)

	update(m, tea.PasteMsg{Content: format.HomePath(folder)})
	update(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Nil(t, m.view.dialog)

	folders, err := settings.Get(t.Context(), cfg, settings.LocalPaths)
	require.NoError(t, err)
	assert.Contains(t, folders, folder)
}

// TestSettingsRemoveFolder covers Remove on a music folder. The confirm dialog names the folder and
// says that its tracks leave the library. n keeps the folder, and y removes it from the settings.
// The last folder's dialog says its tracks stay.
func TestSettingsRemoveFolder(t *testing.T) {
	t.Parallel()

	m, cfg := settingsModel(t, nil)
	music := filepath.Join(xdg.Home, "Music")

	_, err := cfg.Set(t.Context(), settings.LocalPathsKey, []string{music, settingstest.BoardNASFolder})
	require.NoError(t, err)
	update(m, live.SettingsMsg{Pick: theme.Pick{Name: m.opts.Theme, Mode: m.opts.Appearance}})
	require.Equal(t, []string{music, settingstest.BoardNASFolder}, m.view.settings.Folders())

	update(m, removeFolder(m, settingstest.BoardNASFolder))

	dialog, ok := m.view.dialog.(*confirmdialog.Dialog)
	require.True(t, ok)
	assert.Equal(t, "Remove "+settingstest.BoardNASFolder, dialog.Title())
	assert.Equal(t, "Its tracks leave the library.", dialog.Lines()[1].Text)

	update(m, keyRune('n'))
	assert.Nil(t, m.view.dialog)

	update(m, removeFolder(m, settingstest.BoardNASFolder))
	update(m, keyRune('y'))
	assert.Nil(t, m.view.dialog)

	folders, err := settings.Get(t.Context(), cfg, settings.LocalPaths)
	require.NoError(t, err)
	assert.Equal(t, []string{music}, folders)

	update(m, removeFolder(m, music))

	dialog, ok = m.view.dialog.(*confirmdialog.Dialog)
	require.True(t, ok)
	assert.Equal(t, "Its tracks stay in the library.", dialog.Lines()[1].Text, "the last folder's tracks stay")
}

// removeFolder returns the ask of the Settings view's Remove on a music folder.
//
// Parameters:
//   - m: the model, whose Settings view shows.
//   - folder: the folder.
//
// Returns:
//   - panel.RemoveFolderMsg: the ask.
func removeFolder(m *Model, folder string) panel.RemoveFolderMsg {
	state := m.view.settings
	others := slices.ContainsFunc(state.Folders(), func(each string) bool { return each != folder })

	return panel.RemoveFolderMsg{
		Remove: func() tea.Cmd { return state.RemoveFolder(folder) }, Folder: folder, Others: others,
	}
}

// ownNames returns the names of gofi's own playlists, in their order.
func ownNames(t *testing.T, r *listsRig) []string {
	t.Helper()

	all, err := r.own.List(t.Context())
	require.NoError(t, err)

	names := make([]string, 0, len(all))
	for i := range all {
		names = append(names, all[i].Name)
	}

	return names
}

// typeText types text into the open dialog, one key press at a time.
func typeText(t *testing.T, r *listsRig, text string) {
	t.Helper()

	for _, char := range text {
		send(r.m, keyRune(char))
	}
}

// detailTitles returns the titles of the tracks of the Playlists view's detail, in order.
func detailTitles(r *listsRig) []string {
	var titles []string

	for track := range r.m.view.lists.Tracks() {
		titles = append(titles, track.Title)
	}

	return titles
}

// TestNewPlaylist covers n on the list of gofi's own playlists and enter on the row that creates
// one. Both open the New playlist dialog over the panel. An empty name is refused, and a name taken
// says so. A new name creates the playlist, which the list shows.
func TestNewPlaylist(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.playlist(t, "Late Night")
	r.openOwnLists(t)

	r.key(t, "n")
	dialog, ok := r.m.view.dialog.(*playlistname.Dialog)
	require.True(t, ok)
	assert.Equal(t, playlistname.NewTitle, dialog.Title())

	r.key(t, keymap.Enter)
	assert.Equal(t, status.MissingCopy+status.NameWhatCopy, dialog.Status().Text)

	typeText(t, r, "late night")
	r.key(t, keymap.Enter)
	assert.Equal(t, status.NameTakenCopy, dialog.Status().Text, "a name another playlist has in any case is taken")

	r.key(t, keymap.Esc)
	assert.Nil(t, r.m.view.dialog)

	for range 3 {
		r.key(t, keymap.Down)
	}

	require.Equal(t, 3, r.m.view.lists.Cursor(), "the cursor is on the row that creates a playlist")
	r.key(t, keymap.Enter)

	typeText(t, r, "Trip Hop")
	r.key(t, keymap.Enter)

	assert.Nil(t, r.m.view.dialog)
	assert.Equal(t, []string{"Late Night", "Trip Hop"}, ownNames(t, r))
	assert.Contains(t, plainFrame(r.m), "Trip Hop")
}

// TestRenameDeletePlaylist covers e and x on the list of gofi's own playlists. Rename playlist
// opens on the playlist's name. Delete asks with its count and length first. Favorites keeps its
// name and stays.
func TestRenameDeletePlaylist(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.playlist(t, "Late Night", queue.ItemOf(localTrack("Angel")))
	r.openOwnLists(t)

	r.key(t, "e")
	assert.Nil(t, r.m.view.dialog, "Favorites keeps its name")

	r.key(t, "x")
	assert.Nil(t, r.m.view.dialog, "Favorites stays")

	r.key(t, keymap.Down)
	r.key(t, keymap.Down)
	r.key(t, "e")

	dialog, ok := r.m.view.dialog.(*playlistname.Dialog)
	require.True(t, ok)
	assert.Equal(t, "Late Night", dialog.Name())

	typeText(t, r, " 2")
	r.key(t, keymap.Enter)
	assert.Equal(t, []string{"Late Night 2"}, ownNames(t, r))

	r.key(t, "x")

	confirm, ok := r.m.view.dialog.(confirmdialog.Panel)
	require.True(t, ok)
	assert.Equal(t, "Delete Late Night 2", confirm.Title())
	assert.Equal(t, "1 track · 5 min", confirm.Lines()[0].Text)

	r.key(t, keymap.Confirm)
	assert.Empty(t, ownNames(t, r))
	assert.NotContains(t, plainFrame(r.m), "Late Night 2")
}

// TestEditOwnPlaylist covers the keys of a gofi playlist's detail. J and K move the entry under the
// cursor down and up with the cursor. x removes it at once. e renames the playlist. X asks before
// deleting it, which closes the detail.
func TestEditOwnPlaylist(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.playlist(t, "Late Night", queue.ItemOf(localTrack("Angel")), queue.ItemOf(localTrack("Teardrop")),
		queue.ItemOf(localTrack("Exchange")))
	r.openOwnLists(t)
	r.key(t, keymap.Down)
	r.key(t, keymap.Down)
	r.key(t, keymap.Enter)

	require.True(t, r.m.view.lists.Detailed())
	assert.Contains(t, plainFrame(r.m), "e rename · x remove · J/K move · X delete · esc back")

	r.key(t, keymap.MoveDown)
	assert.Equal(t, "Angel", focusedTrack(t, r.m).Title, "the cursor moves with the entry")
	assert.Equal(t, []string{"Teardrop", "Angel", "Exchange"}, detailTitles(r))

	r.key(t, keymap.MoveUp)
	assert.Equal(t, []string{"Angel", "Teardrop", "Exchange"}, detailTitles(r))

	r.key(t, keymap.MoveUp)
	assert.Equal(t, "Angel", focusedTrack(t, r.m).Title, "the first entry moves no higher")

	r.key(t, "x")
	assert.Equal(t, []string{"Teardrop", "Exchange"}, detailTitles(r))

	r.key(t, "e")
	require.IsType(t, &playlistname.Dialog{}, r.m.view.dialog)
	r.key(t, keymap.Esc)

	r.key(t, "X")
	require.IsType(t, confirmdialog.Panel{}, r.m.view.dialog)
	r.key(t, keymap.Confirm)

	assert.False(t, r.m.view.lists.Detailed(), "a deleted playlist's detail closes")
	assert.Empty(t, ownNames(t, r))
}

// TestEditFails covers a change to gofi's own playlists that does not go through, which the
// Playlists view asks the TUI to toast. It also covers wrapped, which leaves no error as none.
func TestEditFails(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.openOwnLists(t)

	bad := catalog.Album{Source: source.PlaylistsKey, Ref: "late-night", Title: "Late Night"}

	drain(t, r.m, r.m.view.lists.Delete(&bad))
	assert.Contains(t, toastTitles(r.m), "Could not change playlist | "+toast.LogBody)
}

// TestDialogLand covers the outcomes of the dialogs whose packages own them, which the model takes
// whatever dialog shows: a station removal the editor refused toasts its failure, an import counts
// what it added in a toast, and a message that is no outcome is left to the other parts.
func TestDialogLand(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)

	drain(t, r.m, send(r.m, stationdialog.RemovedMsg{Err: errEditor, Name: "FIP"}))
	assert.Contains(t, toastTitles(r.m), "Could not remove station | "+toast.LogBody)

	cmd, ok := r.m.dialogLand(stationimport.ImportedMsg{Err: nil, Owner: nil, Tally: stations.Tally{Added: 4}, Gen: 0})
	require.True(t, ok)

	batch, isBatch := cmd().(tea.BatchMsg)
	require.True(t, isBatch)

	for _, ask := range batch {
		if ask != nil {
			r.m.Update(ask())
		}
	}

	assert.Contains(t, toastTitles(r.m), "Stations imported | 4 stations added")

	_, ok = r.m.dialogLand(live.StateMsg{})
	assert.False(t, ok)
}

// TestScrobbleLinkDialogs covers the ask to link a scrobbling service opening the service's link
// dialog once the secrets store is open, nothing for a model with nothing to link with, and
// nothing for a service that does not link.
func TestScrobbleLinkDialogs(t *testing.T) {
	t.Parallel()

	m, _ := settingsModel(t, nil)

	update(m, gated(panel.LinkScrobbleMsg{Service: scrobble.ListenBrainz}))
	assert.Nil(t, m.view.dialog, "nothing to link with")

	m.opts.Hooks.Scrobble = mocks.NewMockScrobbleLinker(t)

	update(m, gated(panel.LinkScrobbleMsg{Service: scrobble.ListenBrainz}))
	assert.IsType(t, &listenbrainzdialog.Dialog{}, m.view.dialog)

	update(m, gated(panel.LinkScrobbleMsg{Service: scrobble.Lastfm}))
	assert.IsType(t, &lastfmdialog.Dialog{}, m.view.dialog)

	m.closeDialog()
	update(m, gated(panel.LinkScrobbleMsg{Service: "spotify"}))
	assert.Nil(t, m.view.dialog, "no other service links")
}

// TestConfirmAsk covers a view's ask before something is done opening the confirmation, whose
// yes does it.
func TestConfirmAsk(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	done := false

	update(m, panel.ConfirmMsg{
		Yes: func() tea.Cmd { done = true; return nil }, Title: "Unlink Last.fm", Button: "Unlink",
		Lines: []panel.ConfirmLine{{Text: "Drops 3 queued plays", Tone: theme.TextDim}},
	})

	dialog, ok := m.view.dialog.(*confirmdialog.Dialog)
	require.True(t, ok)
	assert.Equal(t, "Unlink Last.fm", dialog.Title())
	assert.Equal(t, "Drops 3 queued plays", dialog.Lines()[0].Text)

	update(m, keyRune('y'))
	assert.True(t, done)
}

// TestWelcomeShows covers the first run showing in place of the open tab. The breadcrumb names it,
// and the sidebar lists no source. Init counts its folder's audio files.
func TestWelcomeShows(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, true)
	require.NotNil(t, rig.model.view.welcome)

	drain(t, rig.model, rig.model.Init())

	frame := plainFrame(rig.model)
	assert.Contains(t, frame, caption.FirstRunLabel)
	assert.Contains(t, frame, noSourcesCopy)
	assert.Contains(t, frame, "8,412 audio files found")
	assert.Equal(t, []string{caption.FirstRunLabel}, crumbsOf(&rig.model.view))
}

// TestWelcomeHidden covers the first run not showing when the options do not ask for it, or when
// the model has nothing to keep what it picks with. Init then counts nothing.
func TestWelcomeHidden(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	assert.Nil(t, rig.model.view.welcome)
	assert.Nil(t, rig.model.opening)

	rig.model.opts.Setup = nil
	cmd, asked := rig.model.dialogAsk(panel.WelcomeMsg{})
	assert.True(t, asked)
	assert.Nil(t, cmd)
	assert.Nil(t, rig.model.view.welcome)
}

// TestWelcomeOpensDialogs covers the Navidrome button opening the Add Navidrome / Subsonic dialog
// over the first run. A server added through it shows in the sidebar in place of none yet. The
// Radio button's Add station dialog adds a station, which the Radio view lists as it first opens.
func TestWelcomeOpensDialogs(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, true)
	w := welcomeOf(t, rig.model)

	focusWelcome(t, w, welcomedialog.Navidrome)
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})
	require.IsType(t, &accountdialog.Dialog{}, rig.model.view.dialog)

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Nil(t, rig.model.view.dialog)
	require.NotNil(t, rig.model.view.welcome, "esc closed the dialog over the first run")

	rig.send(t, signin.ServerAddedMsg{Err: nil, Conn: rig.adder.Conn, Albums: menuServerCount, Gen: 0})
	assert.NotContains(t, plainFrame(rig.model), noSourcesCopy)
	assert.Contains(t, plainFrame(rig.model), "Navidrome   2,104")

	focusWelcome(t, w, welcomedialog.Radio)
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})
	require.IsType(t, &stationdialog.Dialog{}, rig.model.view.dialog)

	rig.send(t, tea.PasteMsg{Content: "FIP"})
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})
	rig.send(t, tea.PasteMsg{Content: "https://icecast.radiofrance.fr/fip-hifi.aac"})
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})

	assert.Nil(t, rig.model.view.dialog)
	assert.Equal(t, []string{"FIP=https://icecast.radiofrance.fr/fip-hifi.aac"}, rig.stations.Added)
	assert.False(t, rig.model.view.radio.Loaded(), "the Radio view lists the stations as it first opens")

	rig.send(t, stationdialog.AddedMsg{Err: errFake, Owner: nil, Gen: 0})
	assert.Contains(t, rig.log.String(), "could not add the station")
}

// TestWelcomeOpensSignIns covers the Jellyfin button opening the Add Jellyfin dialog over the
// first run, and the Plex button the Link Plex dialog, which asks plex.tv for a code as it
// opens.
func TestWelcomeOpensSignIns(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, true)
	w := welcomeOf(t, rig.model)

	focusWelcome(t, w, welcomedialog.Jellyfin)
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})
	require.IsType(t, &accountdialog.Dialog{}, rig.model.view.dialog)

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEscape})
	focusWelcome(t, w, welcomedialog.Plex)

	cmd := openFlow(t, rig.model, tea.KeyPressMsg{Code: tea.KeyEnter})
	require.IsType(t, &accountdialog.Dialog{}, rig.model.view.dialog)
	require.NotNil(t, cmd)
	assert.NotNil(t, rig.model.view.welcome, "the dialog shows over the first run")
}

// TestWelcomeStartScans covers Start closing the first run, keeping its folder and scanning it. The
// local files, which are active, list again with what the scan found. A failed scan is logged.
func TestWelcomeStartScans(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, true)
	browser := listingBrowser(source.LocalKey, 3, 3)
	editSource(rig.model.lineup, 0, func(src *source.Connection) { src.Browser = browser })

	focusWelcome(t, welcomeOf(t, rig.model), welcomedialog.Start)
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})

	assert.Nil(t, rig.model.view.welcome)
	assert.Equal(t, [][]string{{"~/Music"}}, rig.setup.kept)
	assert.Equal(t, 1, rig.setup.scans)
	assert.NotEmpty(t, browser.queries, "the local files were listed again")
	assert.Contains(t, plainFrame(rig.model), "● Local")

	rig.send(t, live.ScannedMsg{Err: errFake, Changed: false})
	assert.Contains(t, rig.log.String(), "could not scan the music folders")

	assert.Nil(t, rig.model.landScan(&live.ScannedMsg{Err: nil, Changed: false}), "a scan that changed nothing")

	rig.model.lineup.Choose(source.LocalKey)
	rig.model.lineup.Add(&source.Connection{Key: "zed:9", Name: "Zed"})
	rig.model.lineup.Choose("zed:9")

	before := len(browser.queries)

	for _, msg := range runBatch(t, rig.model.landScan(&live.ScannedMsg{Err: nil, Changed: true})) {
		rig.model.Update(msg)
	}

	assert.Len(t, browser.queries, before+1, "a server that is active lists nothing, and the files are counted")

	total, ok := rig.model.lineup.Total(source.LocalKey)
	require.True(t, ok)
	assert.Equal(t, 3, total, "the sidebar counts the local files")
}

// TestWelcomeSkipKey covers esc on the first run closing it, which leaves the sidebar listing
// the local files.
func TestWelcomeSkipKey(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, true)
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEscape})

	assert.Nil(t, rig.model.view.welcome)
	assert.Empty(t, rig.setup.kept)
	assert.Contains(t, plainFrame(rig.model), "● Local")
}

// TestWelcomeDismissedLogged covers a dismissal that could not be kept being logged.
func TestWelcomeDismissedLogged(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, true)
	db, cfg := settingsDB(t)
	rig.model.opts.Settings = cfg
	rig.send(t, panel.WelcomeMsg{})
	require.NoError(t, db.Close())

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Nil(t, rig.model.view.welcome)
	assert.Contains(t, rig.log.String(), "could not keep the first run dismissed")
}

// focusWelcome moves the Welcome dialog's focus to the first control of a kind, a step at a time
// as tab does.
func focusWelcome(t *testing.T, w *welcomedialog.Dialog, control welcomedialog.Control) {
	t.Helper()

	for range w.ZoneOf(welcomedialog.Start).Index + 1 {
		if w.Focused() == control {
			return
		}

		w.Key(keymap.NextFocus, "")
	}

	require.Failf(t, "no such control", "%d", control)
}

// TestWelcomeKeeps covers what Start keeps through the model's settings and setup: the dismissal
// in ui.first_run, the picked appearance, and the folder, which is then scanned.
func TestWelcomeKeeps(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, true)
	_, cfg := settingsDB(t)
	rig.model.opts.Settings = cfg
	rig.send(t, panel.WelcomeMsg{})

	w := welcomeOf(t, rig.model)
	focusWelcome(t, w, welcomedialog.Light)
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})
	focusWelcome(t, w, welcomedialog.Start)
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})

	on, err := settings.Get(t.Context(), cfg, settings.FirstRun)
	require.NoError(t, err)
	assert.False(t, on)

	appearance, err := cfg.Get(t.Context(), settings.AppearanceKey)
	require.NoError(t, err)
	assert.Equal(t, theme.ModeLight, appearance.Text)

	assert.Equal(t, [][]string{{"~/Music"}}, rig.setup.kept)
	assert.Equal(t, 1, rig.setup.scans)
}

// welcomeOf returns the first run's Welcome dialog, which the model shows beneath the others.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//
// Returns:
//   - *welcomedialog.Dialog: the dialog.
func welcomeOf(t *testing.T, m *Model) *welcomedialog.Dialog {
	t.Helper()

	w, ok := m.view.welcome.(*welcomedialog.Dialog)
	require.True(t, ok, "the first run shows")

	return w
}

// runBatch runs a command and the commands of the batches it returns. It returns what they deliver.
func runBatch(t *testing.T, cmd tea.Cmd) []tea.Msg {
	t.Helper()

	var msgs []tea.Msg

	queued := []tea.Cmd{cmd}
	for len(queued) > 0 {
		next := queued[0]
		queued = queued[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case nil:
			// The command delivered nothing.
		case tea.BatchMsg:
			queued = append(queued, msg...)
		default:
			msgs = append(msgs, msg)
		}
	}

	return msgs
}
