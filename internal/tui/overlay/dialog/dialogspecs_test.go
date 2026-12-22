// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dialog_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	stationdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/station"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/stationimport"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
	radiomocks "github.com/nicholas-fedor/gofi/internal/tui/panel/radio/mocks"
	settingsmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/settings/mocks"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// listsRig is the whole TUI over the board's local files, with its libraries kept in a database of
// the test's own.
//
// The libraries hold gofi's own playlists, the favorites, and the plays.
type listsRig struct {
	*rig.Rig

	// own keeps gofi's own playlists, whose every entry can play.
	own *playlists.Library
}

// available is a check that finds every playlist entry and favorite available, so the tests do not
// depend on the disk.
type available struct{}

// favoritesAvailable is a check that finds every favorite available.
type favoritesAvailable struct{}

// The check serves the playlists and the favorites.
var (
	_ playlists.Checker = available{}
	_ favorites.Checker = favoritesAvailable{}
)

// Check marks every entry available.
//
// Parameters:
//   - items: the entries.
//
// Returns:
//   - []availability.Availability: [availability.Available] for each.
//   - error: nil.
func (available) Check(_ context.Context, items []queue.Item) ([]availability.Availability, error) {
	return availableOf(len(items)), nil
}

// newListsRig builds the rig at the 120x36 board's size, with nothing kept yet.
//
// It is called inside a synctest bubble. The rig leaves each command that waits on a timer waiting
// until the test ends. A toast then still shows while the test reads the frame.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *listsRig: the rig.
func newListsRig(t *testing.T) *listsRig {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	own := playlists.NewLibrary(db, queuetest.Empty, available{})

	favs := favorites.NewLibrary(db, queuetest.Empty, favoritesAvailable{})

	files := rig.ListingBrowser(source.LocalKey, 0, library.AlbumsCount)
	files.Listing = library.BoardAlbums()

	kept := stations.NewLibrary(db)
	r := rig.New(t, &rig.Config{
		HoldTimers: true,
		Options: func(opts *assembly.Options) {
			opts.Playlists, opts.Favorites, opts.History = own, favs, history.NewLog(db)
			opts.Radio.Stations, opts.Radio.Listing = kept, kept
		},
		Sources: []source.Connection{{
			Browser: files, Searcher: &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)},
			Key: source.LocalKey, Name: "Local", Kind: source.LocalKey, Status: source.StatusConnected, InSearch: true,
		}},
	})
	r.Size(120, 36)

	return &listsRig{Rig: r, own: own}
}

// playlist creates one of gofi's own playlists holding items.
//
// Parameters:
//   - t: the test.
//   - name: the playlist's name.
//   - items: its entries.
func (r *listsRig) playlist(t *testing.T, name string, items ...queue.Item) {
	t.Helper()

	_, err := r.own.Create(t.Context(), name)
	require.NoError(t, err)

	if len(items) > 0 {
		_, err = r.own.Add(t.Context(), name, items)
		require.NoError(t, err)
	}
}

// Check marks every favorite available.
//
// Parameters:
//   - favs: the favorites.
//
// Returns:
//   - []availability.Availability: [availability.Available] for each.
//   - error: nil.
func (favoritesAvailable) Check(_ context.Context, favs []favorites.Favorite) ([]availability.Availability, error) {
	return availableOf(len(favs)), nil
}

// availableOf returns n availabilities, each [availability.Available].
//
// Parameters:
//   - n: how many.
//
// Returns:
//   - []availability.Availability: the availabilities.
func availableOf(n int) []availability.Availability {
	found := make([]availability.Availability, 0, n)
	for range n {
		found = append(found, availability.Available)
	}

	return found
}

// openOwnLists opens the Playlists view, which lists gofi's own lists.
//
// Parameters:
//   - t: the test.
func (r *listsRig) openOwnLists(t *testing.T) {
	t.Helper()

	r.Press(panelview.TabPlaylists.Key())
	require.Contains(t, r.Lines()[1], "source gofi")
}

// ownNames returns the names of gofi's own playlists, in their order.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - []string: the names.
func ownNames(t *testing.T, r *listsRig) []string {
	t.Helper()

	all, err := r.own.List(t.Context(), playlists.DefaultSort)
	require.NoError(t, err)

	names := make([]string, 0, len(all))
	for i := range all {
		names = append(names, all[i].Name)
	}

	return names
}

// detailTitles returns the titles of the tracks of the Playlists view's detail in the order its
// rows show them.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - []string: the titles.
func detailTitles(r *rig.Rig) []string {
	var titles []string

	for _, line := range r.Lines() {
		cells := []rune(line)
		if len(cells) <= sidebarWidth || !strings.Contains(line, "Massive Attack") {
			continue
		}

		fields := strings.Fields(strings.Trim(string(cells[sidebarWidth:]), "│ "))
		if len(fields) > 1 {
			titles = append(titles, fields[1])
		}
	}

	return titles
}

// TestOpenFolderDialog covers the Add folder dialog over the Settings view adding a folder under ~.
//
// The music folders setting expands the path and keeps it once a folder exists there, and the
// dialog closes.
func TestOpenFolderDialog(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		folder := filepath.Join(xdg.Home, "music-"+t.Name())
		require.NoError(t, os.MkdirAll(folder, 0o700))
		t.Cleanup(func() { _ = os.RemoveAll(folder) })

		r := rig.New(t, &rig.Config{})
		r.Size(120, 36)
		r.Send(panelview.OpenSettingsMsg{Section: panelview.SettingsLibrary})

		r.Press("enter")
		require.Contains(t, r.Frame(), "╭─ Add folder")

		r.Send(tea.PasteMsg{Content: format.HomePath(folder)})
		r.Press("enter")
		assert.NotContains(t, r.Frame(), "╭─ Add folder")

		folders, err := settings.Get(t.Context(), r.Session.Settings, settings.LocalPaths)
		require.NoError(t, err)
		assert.Contains(t, folders, folder)
	})
}

// TestSettingsRemoveFolder covers Remove on a music folder.
//
// The confirm dialog shows the folder's path and says that its tracks leave the library. "n" keeps
// the folder, and "y" removes it from the settings. The last folder's dialog says its tracks stay.
func TestSettingsRemoveFolder(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{})
		r.Size(120, 36)

		music := filepath.Join(xdg.Home, "Music")

		// The setting keeps absolute paths, which start with a drive on Windows.
		nas, err := filepath.Abs(settingstest.BoardNASFolder)
		require.NoError(t, err)

		_, err = r.Session.Settings.Set(t.Context(), settings.LocalPathsKey, []string{music, nas})
		require.NoError(t, err)
		r.Send(live.SettingsMsg{Pick: theme.Pick{Name: "gofi", Mode: theme.ModeDark}})
		r.Send(panelview.OpenSettingsMsg{Section: panelview.SettingsLibrary})
		require.Contains(t, r.Frame(), "~/Music")
		require.Contains(t, r.Frame(), filepath.ToSlash(nas))

		// From Music folders past ~/Music to the NAS folder.
		r.Press("down", "down", "enter")
		assert.Contains(t, r.Frame(), "╭─ Remove "+filepath.ToSlash(nas))
		assert.Contains(t, r.Frame(), "Its tracks leave the library.")

		r.Press("n")
		assert.NotContains(t, r.Frame(), "╭─ Remove")

		r.Press("enter", "y")
		assert.NotContains(t, r.Frame(), "╭─ Remove")

		folders, err := settings.Get(t.Context(), r.Session.Settings, settings.LocalPaths)
		require.NoError(t, err)
		assert.Equal(t, []string{music}, folders)

		r.Press("up", "enter")
		assert.Contains(t, r.Frame(), "╭─ Remove ~/Music")
		assert.Contains(t, r.Frame(), "Its tracks stay in the library.", "the last folder's tracks stay")
	})
}

// TestNewPlaylist covers n on the list of gofi's own playlists and enter on the row that creates
// one.
//
// Both open the New playlist dialog over the panel. An empty name is refused, and a name taken says
// so. A new name creates the playlist, which the list shows.
func TestNewPlaylist(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)
		r.playlist(t, "Late Night")
		r.openOwnLists(t)

		r.Press("n")
		require.Contains(t, r.Frame(), "╭─ "+newPlaylistTitle)

		r.Press(keymap.Enter)
		assert.Contains(t, r.Frame(), status.MissingCopy+status.NameWhatCopy)

		r.Press(strings.Split("late night", "")...)
		r.Press(keymap.Enter)
		assert.Contains(t, r.Frame(), status.NameTakenCopy, "a name another playlist has in any case is taken")

		r.Press(keymap.Esc)
		assert.NotContains(t, r.Frame(), "╭─ "+newPlaylistTitle)

		r.Press(keymap.Down, keymap.Down, keymap.Down)
		require.Equal(t, []string{"+ New playlist"}, r.CursorTexts("Playlists"),
			"the cursor is on the row that creates a playlist")
		r.Press(keymap.Enter)
		require.Contains(t, r.Frame(), "╭─ "+newPlaylistTitle)

		r.Press(strings.Split("Trip Hop", "")...)
		r.Press(keymap.Enter)

		assert.NotContains(t, r.Frame(), "╭─ "+newPlaylistTitle)
		assert.Equal(t, []string{"Trip Hop", "Late Night"}, ownNames(t, r), "the newest first")
		assert.Contains(t, r.Frame(), "Trip Hop")
	})
}

// TestRenameDeletePlaylist covers e and x on the list of gofi's own playlists.
//
// Rename playlist opens on the playlist's name, and Delete asks with its count and length first.
// Favorites keeps its name and stays.
func TestRenameDeletePlaylist(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)
		r.playlist(t, "Late Night", queue.ItemOf(library.LocalTrack("Angel")))
		r.openOwnLists(t)

		r.Press("e")
		assert.NotContains(t, r.Frame(), "╭─ "+renamePlaylistTitle, "Favorites keeps its name")

		r.Press("x")
		assert.NotContains(t, r.Frame(), "╭─ Delete", "Favorites stays")

		r.Press(keymap.Down, keymap.Down, "e")
		require.Contains(t, r.Frame(), "╭─ "+renamePlaylistTitle)
		assert.Contains(t, fieldRow(t, r.Rig, "Name"), "Late Night"+designtest.CaretMark)

		r.Press(strings.Split(" 2", "")...)
		r.Press(keymap.Enter)
		assert.Equal(t, []string{"Late Night 2"}, ownNames(t, r))

		r.Press("x")
		require.Contains(t, r.Frame(), "╭─ Delete Late Night 2")
		assert.Contains(t, r.Frame(), "1 track · 5 min")

		r.Press(keymap.Confirm)
		assert.Empty(t, ownNames(t, r))
		assert.NotContains(t, r.Frame(), "Late Night 2")
	})
}

// TestEditOwnPlaylist covers the keys of a gofi playlist's detail.
//
// J and K move the entry under the cursor down and up with the cursor, x removes it at once, e
// renames the playlist, and X asks before deleting it, which closes the detail.
func TestEditOwnPlaylist(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)
		r.playlist(t, "Late Night", queue.ItemOf(library.LocalTrack("Angel")), queue.ItemOf(library.LocalTrack("Teardrop")),
			queue.ItemOf(library.LocalTrack("Exchange")))
		r.openOwnLists(t)
		r.Press(keymap.Down, keymap.Down, keymap.Enter)

		require.Contains(t, r.Frame(), "e rename · x remove · J/K move · X delete · esc back")

		r.Press(keymap.MoveDown)
		assert.Equal(t, []string{"Angel"}, r.CursorTexts("Late Night"), "the cursor moves with the entry")
		assert.Equal(t, []string{"Teardrop", "Angel", "Exchange"}, detailTitles(r.Rig))

		r.Press(keymap.MoveUp)
		assert.Equal(t, []string{"Angel", "Teardrop", "Exchange"}, detailTitles(r.Rig))

		r.Press(keymap.MoveUp)
		assert.Equal(t, []string{"Angel"}, r.CursorTexts("Late Night"), "the first entry moves no higher")

		r.Press("x")
		assert.Equal(t, []string{"Teardrop", "Exchange"}, detailTitles(r.Rig))

		r.Press("e")
		require.Contains(t, r.Frame(), "╭─ "+renamePlaylistTitle)
		r.Press(keymap.Esc)

		r.Press("X")
		require.Contains(t, r.Frame(), "╭─ Delete Late Night")
		r.Press(keymap.Confirm)

		assert.NotContains(t, r.Frame(), "e rename · x remove · J/K move · X delete · esc back",
			"a deleted playlist's detail closes")
		assert.Empty(t, ownNames(t, r))
	})
}

// TestEditFails covers a change to gofi's own playlists that does not go through. The Playlists
// view has the TUI show a toast for it.
func TestEditFails(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)
		r.playlist(t, "Late Night")
		r.openOwnLists(t)
		r.Press(keymap.Down, keymap.Down, "x")
		require.Contains(t, r.Frame(), "╭─ Delete Late Night")

		late, err := r.own.Find(t.Context(), "Late Night")
		require.NoError(t, err)

		_, err = r.own.Delete(t.Context(), late.ID, late.Count)
		require.NoError(t, err)

		r.Press(keymap.Confirm)
		assert.Contains(t, r.Toasts(), rig.Toast{Title: "Could not change playlist", Body: ask.FailureBody(nil)})
	})
}

// TestDialogLand covers the outcomes of the dialogs whose packages own them, which the TUI takes
// whatever dialog shows.
//
// A station removal the editor refused toasts its failure, and an import counts what it added in a
// toast.
func TestDialogLand(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{HoldTimers: true})
		r.Size(120, 36)

		editor := radiotest.NewStations()
		editor.RemoveErr, editor.Playlist = errFake, radiotest.ImportPlaylist()
		rt := &dialog.Runtime{Ctx: t.Context(), Run: designtest.Run(t), Now: nil}

		r.Send(removedStation(t, editor, rt))
		assert.Contains(t, r.Toasts(), rig.Toast{Title: "Could not remove station", Body: ask.FailureBody(nil)})

		r.Send(importedStations(t, editor, rt))
		assert.Contains(t, r.Toasts(), rig.Toast{Title: "Stations imported", Body: "4 stations added"})
	})
}

// removedStation removes FIP through the Edit station dialog's Remove and the question that
// follows, over editor, and returns the outcome the question's command delivers.
//
// Parameters:
//   - t: the test.
//   - editor: the stations, which removes the station.
//   - rt: the runtime the dialogs run their work with.
//
// Returns:
//   - tea.Msg: the outcome.
func removedStation(t *testing.T, editor *radiotest.Stations, rt *dialog.Runtime) tea.Msg {
	t.Helper()

	spec := stationdialog.Spec(editor)

	edit, _ := designtest.Opened(t, spec, rt, ask.EditStationMsg{
		Name: "FIP", URL: "https://fip.example/stream", Genre: "", Country: "",
	})

	asked, _ := edit.Click(designtest.Control(t, edit, box.RemoveCopy))
	require.NotNil(t, asked)

	question, _ := designtest.Opened(t, spec, rt, asked())

	removed, closed := question.Key(keymap.Enter, "")
	require.True(t, closed)
	require.NotNil(t, removed)

	return removed()
}

// importedStations imports the board's playlist through the Import M3U/PLS dialog over editor, with
// the two stations the Radio board lists known, and returns the outcome the import delivers.
//
// Parameters:
//   - t: the test.
//   - editor: the stations, which read the playlist and import it.
//   - rt: the runtime the dialog runs its work with.
//
// Returns:
//   - tea.Msg: the outcome, which counts four stations added.
func importedStations(t *testing.T, editor *radiotest.Stations, rt *dialog.Runtime) tea.Msg {
	t.Helper()

	known := radiotest.ImportPlaylist()[4:]
	importer, _ := designtest.Opened(t, stationimport.Spec(editor), rt, ask.ImportStationsMsg{Known: known})
	importer.Paste(radiotest.ImportPath)

	read, _ := importer.Key(keymap.Enter, "")
	require.False(t, designtest.Landed(t, importer, read))

	imported, closed := importer.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, imported)

	return imported()
}

// TestScrobbleLinkDialogs covers what the ask to link a scrobbling service opens:
//   - the service's link dialog once the secrets store is open.
//   - nothing for a TUI with nothing to link with.
//   - nothing for a service that does not link.
func TestScrobbleLinkDialogs(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{})
		r.Size(120, 36)
		before := r.Frame()

		r.Send(gated(ask.LinkScrobbleMsg{Service: scrobble.ListenBrainz}))
		assert.Equal(t, before, r.Frame(), "nothing to link with")

		r = rig.New(t, &rig.Config{Options: func(opts *assembly.Options) {
			opts.Hooks.Scrobble = settingsmocks.NewMockScrobbleLinker(t)
		}})
		r.Size(120, 36)

		r.Send(gated(ask.LinkScrobbleMsg{Service: scrobble.ListenBrainz}))
		assert.Contains(t, r.Frame(), "╭─ Link ListenBrainz")

		r.Send(gated(ask.LinkScrobbleMsg{Service: scrobble.Lastfm}))
		assert.Contains(t, r.Frame(), "╭─ Link Last.fm")
		assert.NotContains(t, r.Frame(), "╭─ Link ListenBrainz")

		r.Press(keymap.Esc)
		before = r.Frame()
		r.Send(gated(ask.LinkScrobbleMsg{Service: "spotify"}))
		assert.Equal(t, before, r.Frame(), "no other service links")
	})
}

// TestConfirmAsk covers a view's ask before something is done opening the confirmation, whose yes
// does it.
func TestConfirmAsk(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{})
		r.Size(120, 36)

		done := false

		r.Send(ask.ConfirmMsg{
			Yes: func() tea.Cmd { done = true; return nil }, Title: "Unlink Last.fm", Button: "Unlink",
			Lines: []ask.ConfirmLine{{Text: "Drops 3 queued plays", Tone: theme.TextDim}},
		})

		assert.Contains(t, r.Frame(), "╭─ Unlink Last.fm")
		assert.Contains(t, r.Frame(), "Drops 3 queued plays")

		r.Press(keymap.Confirm)
		assert.True(t, done)
	})
}

// welcomeHeader returns the words of the header before the search field, which are gofi and the
// breadcrumb.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - []string: the words.
func welcomeHeader(r *rig.Rig) []string {
	crumbs, _, _ := strings.Cut(r.Lines()[0], "/")

	return strings.Fields(crumbs)
}

// tabs presses the tab key several times, which moves the focus of the dialog on top as many
// controls on.
//
// Parameters:
//   - r: the rig.
//   - n: how many presses.
func tabs(r *rig.Rig, n int) {
	for range n {
		r.Press(keymap.NextFocus)
	}
}

// TestWelcomeShows covers the first run showing in place of the open tab.
//
// The breadcrumb names it, the sidebar lists no source, and Init counts its folder's audio files.
func TestWelcomeShows(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr := newFlowRig(t, nil, true, nil)
		require.Contains(t, fr.Frame(), welcomeTitle)

		fr.Start()

		shown := fr.Frame()
		assert.Contains(t, shown, caption.FirstRunLabel)
		assert.Contains(t, shown, "none yet")
		assert.Contains(t, shown, "8,412 audio files found")
		assert.Equal(t, []string{"gofi", "›", caption.FirstRunLabel}, welcomeHeader(fr.Rig))
	})
}

// TestWelcomeHidden covers the first run not showing when the settings do not ask for it, or when
// the TUI has nothing to keep what it picks with.
//
// Init then counts nothing.
func TestWelcomeHidden(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		// The library expects no call, so a count of the folder's audio files fails the test.
		uncounted := mocks.NewMockFolderScanner(t)
		fr := newFlowRig(t, nil, false, nil, func(_ *flowRig, opts *assembly.Options) { opts.Library = uncounted })
		fr.Start()
		assert.NotContains(t, fr.Frame(), welcomeTitle)

		without := newFlowRig(t, nil, true, nil, func(_ *flowRig, opts *assembly.Options) { opts.Library = nil })
		without.Start()

		before := without.Frame()
		assert.NotContains(t, before, welcomeTitle)

		without.Send(ask.WelcomeMsg{})
		assert.Equal(t, before, without.Frame())
	})
}

// TestWelcomeOpensDialogs covers the Navidrome button opening the Add Navidrome / Subsonic dialog
// over the first run.
//
// A server added through it shows in the sidebar in place of none yet. The Radio button's Add
// station dialog adds a station, which the Radio view lists as it first opens. The add itself makes
// no call to the view's lister.
func TestWelcomeOpensDialogs(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr := newFlowRig(t, nil, true, nil, func(_ *flowRig, opts *assembly.Options) {
			opts.Radio.Listing = radiomocks.NewMockStationLister(t)
		})

		// From the folder past add folder and Jellyfin to Navidrome.
		tabs(fr.Rig, 3)
		fr.Press(keymap.Enter)
		require.Contains(t, fr.Frame(), "╭─ "+subsonicTitle)

		fr.Press(keymap.Esc)
		assert.NotContains(t, fr.Frame(), "╭─ "+subsonicTitle)
		require.Contains(t, fr.Frame(), welcomeTitle, "esc closed the dialog over the first run")

		fr.Send(ask.ServerAddedMsg{Err: nil, Conn: fr.adder.Conn, Albums: accountstest.ServerAlbums, Gen: 0})
		assert.NotContains(t, fr.Frame(), "none yet")
		assert.Contains(t, fr.Frame(), "Navidrome   2,104")

		// From Navidrome past Plex to Radio.
		tabs(fr.Rig, 2)
		fr.Press(keymap.Enter)
		require.Contains(t, fr.Frame(), "╭─ Add station")

		fr.Send(tea.PasteMsg{Content: "FIP"})
		fr.Press(keymap.Enter)
		fr.Send(tea.PasteMsg{Content: "https://icecast.radiofrance.fr/fip-hifi.aac"})
		fr.Press(keymap.Enter)

		assert.NotContains(t, fr.Frame(), "╭─ Add station")
		assert.Equal(t, []string{"FIP=https://icecast.radiofrance.fr/fip-hifi.aac"}, fr.stations.Added)

		failing := radiotest.NewStations()
		failing.AddErr = errFake

		add, _ := designtest.Opened(t, stationdialog.Spec(failing),
			&dialog.Runtime{Ctx: t.Context(), Run: designtest.Run(t), Now: nil}, ask.AddStationMsg{})
		add.Paste("FIP")
		add.Key(keymap.Enter, "")
		add.Paste("https://icecast.radiofrance.fr/fip-hifi.aac")

		added, _ := add.Key(keymap.Enter, "")
		require.NotNil(t, added)

		fr.Send(added())
		assert.Contains(t, fr.log.String(), "could not add the station")
	})
}

// TestWelcomeOpensSignIns covers the Jellyfin and Plex buttons opening their dialogs over the
// first run.
//
// Jellyfin opens the Add Jellyfin dialog. Plex opens the Link Plex dialog, which asks plex.tv for a
// code as it opens.
func TestWelcomeOpensSignIns(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr := newFlowRig(t, nil, true, nil)

		// From the folder past add folder to Jellyfin.
		tabs(fr.Rig, 2)
		fr.Press(keymap.Enter)
		require.Contains(t, fr.Frame(), "╭─ Add Jellyfin")

		fr.Press(keymap.Esc)

		// From Jellyfin past Navidrome to Plex.
		tabs(fr.Rig, 2)

		cmd := openFlow(fr.Rig, fr.Key(keymap.Enter))
		require.Contains(t, fr.Frame(), "╭─ Link Plex")
		require.NotNil(t, cmd)
		assert.Equal(t, []string{"gofi", "›", caption.FirstRunLabel}, welcomeHeader(fr.Rig),
			"the dialog shows over the first run")
	})
}

// TestWelcomeStartScans covers Start closing the first run, keeping its folder and scanning it.
//
// The active local files list again with what the scan found. A failed scan is logged, and a scan
// that changed nothing starts nothing. Once a server is active, a scan that changed the files lists
// nothing and counts the files.
func TestWelcomeStartScans(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr := newFlowRig(t, nil, true, nil)
		browser := rig.ListingBrowser(source.LocalKey, 3, 3)
		fr.Put(&source.Connection{
			Browser: browser, Key: source.LocalKey, Name: "Local", Kind: source.LocalKey,
			Status: source.StatusConnected, InSearch: true,
		})

		// From the folder to Start, the twelfth control.
		tabs(fr.Rig, 11)
		fr.Press(keymap.Enter)

		assert.NotContains(t, fr.Frame(), welcomeTitle)
		fr.setup.AssertNumberOfCalls(t, "KeepFolders", 1)
		fr.setup.AssertCalled(t, "KeepFolders", mock.Anything, []string{filepath.FromSlash("~/Music")})
		fr.setup.AssertNumberOfCalls(t, "Scan", 1)
		assert.NotEmpty(t, browser.Queries, "the local files were listed again")
		assert.Contains(t, fr.Frame(), "● Local")

		fr.Send(ask.ScannedMsg{Err: errFake, Changed: false})
		assert.Contains(t, fr.log.String(), "could not scan the music folders")

		assert.Nil(t, fr.Update(ask.ScannedMsg{Err: nil, Changed: false}), "a scan that changed nothing")

		fr.Put(&source.Connection{
			Browser: rig.ListingBrowser("zed:9", 0, 0), Key: "zed:9", Name: "Zed", Kind: accounts.KindSubsonic,
			Label: "Subsonic", Status: source.StatusConnected, InSearch: true,
		})
		fr.Send(panelview.ActivateSourceMsg{Key: "zed:9", Step: 0})
		require.Contains(t, sidebarSources(fr.Rig), "▎ ● Zed 0")

		before := len(browser.Queries)

		fr.Send(ask.ScannedMsg{Err: nil, Changed: true})

		assert.Len(t, browser.Queries, before+1, "a server that is active lists nothing, and the files are counted")
		assert.Contains(t, sidebarSources(fr.Rig), "● Local 3", "the sidebar counts the local files")
	})
}

// TestWelcomeSkipKey covers esc on the first run closing it, which leaves the sidebar listing the
// local files.
func TestWelcomeSkipKey(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr := newFlowRig(t, nil, true, nil)
		fr.Press(keymap.Esc)

		assert.NotContains(t, fr.Frame(), welcomeTitle)
		fr.setup.AssertNotCalled(t, "KeepFolders", mock.Anything, mock.Anything)
		assert.Contains(t, fr.Frame(), "● Local")
	})
}

// TestWelcomeDismissedLogged covers a dismissal that could not be kept being logged.
func TestWelcomeDismissedLogged(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
		require.NoError(t, err)

		cfg := settings.New(db, settings.Builtin())

		fr := newFlowRig(t, nil, true, nil, func(_ *flowRig, opts *assembly.Options) { opts.Settings = cfg })
		require.Contains(t, fr.Frame(), welcomeTitle)
		require.NoError(t, db.Close())

		fr.Press(keymap.Esc)
		assert.NotContains(t, fr.Frame(), welcomeTitle)
		assert.Contains(t, fr.log.String(), "could not keep the first run dismissed")
	})
}

// TestWelcomeKeeps covers what Start keeps through the TUI's settings and setup.
//
// It keeps these:
//   - the dismissal in ui.first_run.
//   - the picked appearance.
//   - the folder is then scanned.
func TestWelcomeKeeps(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr := newFlowRig(t, nil, true, nil)

		// Light is the tenth control from the folder, and Start is the twelfth.
		tabs(fr.Rig, 9)
		fr.Press(keymap.Enter)
		tabs(fr.Rig, 2)
		fr.Press(keymap.Enter)

		cfg := fr.Session.Settings

		firstRun, err := cfg.Get(t.Context(), settings.FirstRunKey)
		require.NoError(t, err)
		assert.Equal(t, "false", firstRun.Text)

		appearance, err := cfg.Get(t.Context(), settings.AppearanceKey)
		require.NoError(t, err)
		assert.Equal(t, theme.ModeLight, appearance.Text)

		fr.setup.AssertNumberOfCalls(t, "KeepFolders", 1)
		fr.setup.AssertCalled(t, "KeepFolders", mock.Anything, []string{filepath.FromSlash("~/Music")})
		fr.setup.AssertNumberOfCalls(t, "Scan", 1)
	})
}
