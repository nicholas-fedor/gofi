// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package addto_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/addto"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// listsRig is the whole TUI at 120x36 over the design albums as the local files'.
//
// A database of its own keeps gofi's own playlists, the favorites and the plays. Every design
// album holds the album detail's tracks.
type listsRig struct {
	// r is the TUI.
	r *rig.Rig
	// own keeps gofi's own playlists, every entry of which can play.
	own *playlists.Library
	// favs keeps the favorites, every one of which can play.
	favs *favorites.Library
	// plays keeps the plays.
	plays *history.Log
	// files is the local files' browser.
	files *library.AlbumsBrowser
}

// everyEntry finds every playlist entry available, so the tests do not depend on the disk.
type everyEntry struct{}

// everyFavorite finds every favorite available, so the tests do not depend on the disk.
type everyFavorite struct{}

// failingTracks is a source's browser that lists its albums but fails to list any album's tracks.
type failingTracks struct {
	*library.AlbumsBrowser
}

// What the tests read on the frame.
const (
	// menuTop is the top border of the open menu.
	menuTop = "╭─ Add to playlist ─"
	// addedPrefix starts the title of the toast for tracks added to a playlist, before its name.
	addedPrefix = "Added to "
	// addFailedTitle is the title of the toast for tracks that could not be added.
	addFailedTitle = "Could not add to playlist"
	// fullTop is the first row of the full layout's main panel, under the header.
	fullTop = 1
)

// The fakes serve the TUI as the checks of the libraries and as a source's browser.
var (
	_ playlists.Checker = everyEntry{}
	_ favorites.Checker = everyFavorite{}
	_ source.Browser    = failingTracks{}
)

// TestMain points the home and XDG directories at a temporary directory, since every rig opens a
// session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// Check marks every entry available.
//
// Parameters:
//   - items: the entries.
//
// Returns:
//   - []availability.Availability: [availability.Available] for each.
//   - error: nil.
func (everyEntry) Check(_ context.Context, items []queue.Item) ([]availability.Availability, error) {
	found := make([]availability.Availability, 0, len(items))
	for range items {
		found = append(found, availability.Available)
	}

	return found, nil
}

// Check marks every favorite available.
//
// Parameters:
//   - favs: the favorites.
//
// Returns:
//   - []availability.Availability: [availability.Available] for each.
//   - error: nil.
func (everyFavorite) Check(_ context.Context, favs []favorites.Favorite) ([]availability.Availability, error) {
	found := make([]availability.Availability, 0, len(favs))
	for range favs {
		found = append(found, availability.Available)
	}

	return found, nil
}

// AlbumTracks fails.
//
// Returns:
//   - []catalog.Track: nil.
//   - error: the failure.
func (failingTracks) AlbumTracks(context.Context, string) ([]catalog.Track, error) {
	return nil, errors.New("gone")
}

// newListsRig builds the TUI over the design albums as the local files'.
//
// It keeps gofi's own playlists, the favorites and the plays. Each starts empty. It is called
// inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - wrap: returns the browser the local files list through, given the design albums' browser.
//
// Returns:
//   - *listsRig: the rig.
func newListsRig(t *testing.T, wrap func(*library.AlbumsBrowser) source.Browser) *listsRig {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	own := playlists.NewLibrary(db, queuetest.Empty)
	own.UseChecker(everyEntry{})

	favs := favorites.NewLibrary(db, queuetest.Empty)
	favs.UseChecker(everyFavorite{})

	lists := &listsRig{r: nil, own: own, favs: favs, plays: history.NewLog(db), files: designFiles()}

	lists.r = filesRig(t, wrap(lists.files), func(opts *assembly.Options) {
		opts.Playlists, opts.Favorites, opts.History = lists.own, lists.favs, lists.plays
	})

	return lists
}

// filesRig builds the TUI over a browser as the local files' and sizes it to the 120x36 board.
//
// The local files show as connected and search nothing. Its Sources view lists no servers. The
// rig holds the toasts' timers, so the toasts the commands raise still show. It is called inside a
// synctest bubble.
//
// Parameters:
//   - t: the test.
//   - browser: the local files' browser.
//   - keep: changes the options the TUI is built from, such as to hand it what gofi keeps.
//
// Returns:
//   - *rig.Rig: the TUI.
func filesRig(t *testing.T, browser source.Browser, keep func(opts *assembly.Options)) *rig.Rig {
	t.Helper()

	listed := rig.Over(browser)
	listed[0].Status = source.StatusConnected
	listed[0].Searcher = &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}

	r := rig.New(t, &rig.Config{
		Settings: nil, Sources: listed, HoldTimers: true,
		Options: func(opts *assembly.Options) {
			opts.Accounts = accountstest.NewSourceAdmin()

			keep(opts)
		},
	})
	r.Size(120, 36)

	return r
}

// designFiles returns a browser of the design albums, every one of which holds the album detail's
// tracks.
//
// Returns:
//   - *library.AlbumsBrowser: the browser.
func designFiles() *library.AlbumsBrowser {
	files := rig.ListingBrowser(source.LocalKey, 0, library.AlbumsCount)
	files.Listing = library.BoardAlbums()
	files.Tracks = library.DetailTracks()

	return files
}

// designAlbums returns the design albums' browser as the local files list through it.
//
// Parameters:
//   - files: the browser.
//
// Returns:
//   - source.Browser: the browser.
func designAlbums(files *library.AlbumsBrowser) source.Browser {
	return files
}

// menuShows reports whether the Add to playlist menu shows on the frame.
//
// Parameters:
//   - r: the TUI.
//
// Returns:
//   - bool: whether it does.
func menuShows(r *rig.Rig) bool {
	return strings.Contains(r.Frame(), menuTop)
}

// onCursor reports whether a text shows in the cursor's selection colors where it first shows.
//
// Parameters:
//   - t: the test.
//   - r: the TUI.
//   - text: the text.
//
// Returns:
//   - bool: whether it does.
func onCursor(t *testing.T, r *rig.Rig, text string) bool {
	t.Helper()

	_, row := r.Cell(text)
	selected := designtest.Palette(t).Style(theme.SelectionFg, theme.SelectionBg, true)

	return designtest.StyleAt(t, r.Rows()[row], text) == designtest.StyleCode(t, selected)
}

// toasts counts the toasts that show with a title and a body.
//
// Parameters:
//   - r: the TUI.
//   - title: the toast's title.
//   - body: the toast's body.
//
// Returns:
//   - int: how many show.
func toasts(r *rig.Rig, title, body string) int {
	count := 0

	for _, toast := range r.Toasts() {
		if toast == (rig.Toast{Title: title, Body: body}) {
			count++
		}
	}

	return count
}

// entryTitles returns the titles of the entries of one of gofi's own playlists.
//
// Parameters:
//   - t: the test.
//   - lists: the rig.
//   - name: the playlist's name.
//
// Returns:
//   - []string: the titles, in order.
func entryTitles(t *testing.T, lists *listsRig, name string) []string {
	t.Helper()

	playlist, err := lists.own.Find(t.Context(), name)
	require.NoError(t, err)

	items, _, err := lists.own.Items(t.Context(), playlist.ID)
	require.NoError(t, err)

	titles := make([]string, 0, len(items))
	for i := range items {
		titles = append(titles, items[i].Title)
	}

	return titles
}

// playlist creates one of gofi's own playlists, empty.
//
// Parameters:
//   - t: the test.
//   - lists: the rig.
//   - name: the playlist's name.
func playlist(t *testing.T, lists *listsRig, name string) {
	t.Helper()

	_, err := lists.own.Create(t.Context(), name)
	require.NoError(t, err)
}

// favor marks a favorite a second after the one before it.
//
// The Favorites list shows the newest first, so it shows this one first.
//
// Parameters:
//   - t: the test of the bubble.
//   - lists: the rig.
//   - fav: the favorite.
func favor(t *testing.T, lists *listsRig, fav favorites.Favorite) {
	t.Helper()

	time.Sleep(time.Second)

	_, err := lists.favs.Add(t.Context(), &fav)
	require.NoError(t, err)
}

// favoriteTrackOf returns the favorite of an item as a track.
//
// Parameters:
//   - t: the test.
//   - item: the item.
//
// Returns:
//   - favorites.Favorite: the favorite.
func favoriteTrackOf(t *testing.T, item *queue.Item) favorites.Favorite {
	t.Helper()

	fav, err := favorites.FromItem(item, favorites.KindTrack)
	require.NoError(t, err)

	return fav
}

// localTrack returns a local track of the tests, whose ref is its title's path.
//
// Parameters:
//   - title: the track's title.
//
// Returns:
//   - catalog.Track: the track.
func localTrack(title string) catalog.Track {
	return catalog.Track{
		Source: source.LocalKey, Ref: "/music/" + title + ".flac", Title: title, Artist: "Massive Attack",
		Album: "Mezzanine", AlbumRef: "Massive Attack\x1fMezzanine", Duration: designtest.MinSec(5, 0),
	}
}

// playing returns the state of the controller playing one item.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - playback.State: the state.
func playing(item queue.Item) playback.State {
	return playback.State{
		Queue: []queue.Entry{{Item: item, ID: 1}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
	}
}

// TestAddToPlaylist covers P adding to one of gofi's own playlists.
//
// P on the track under an album detail's cursor opens the menu under the row. The menu lists
// gofi's own playlists and the row that creates one. enter adds the track to the playlist under
// the cursor and says so. P on an album of the list adds its tracks, counting them.
func TestAddToPlaylist(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lists := newListsRig(t, designAlbums)
		r := lists.r

		playlist(t, lists, "Road Trip 2026")
		playlist(t, lists, "Late Night")

		r.Click(r.Cell(lists.files.Listing[1].Title))
		r.Press(keymap.AddTo)
		require.True(t, menuShows(r))
		assert.Contains(t, r.Frame(), "╭─ Add to playlist ─")
		assert.Contains(t, r.Frame(), "│ Late Night")
		assert.Contains(t, r.Frame(), "│ Road Trip 2026")

		r.Press(keymap.Down, keymap.Enter)
		assert.False(t, menuShows(r))
		assert.Equal(t, 1, toasts(r, addedPrefix+"Road Trip 2026", "Dummy · 11 tracks"))
		assert.Len(t, entryTitles(t, lists, "Road Trip 2026"), 11)

		r.Press(keymap.Enter)
		require.Contains(t, r.Frame(), "gofi › Albums › Dummy")
		r.Press(keymap.Down)

		r.Press(keymap.AddTo)
		require.True(t, menuShows(r))

		rows := r.Lines()
		assert.Contains(t, rows[fullTop+15], "   3╭─ Add to playlist", "the menu hangs under the row under the cursor")
		assert.Contains(t, rows[fullTop+16], "│ Late Night")

		r.Press(keymap.Enter)
		assert.Equal(t, 1, toasts(r, addedPrefix+"Late Night", "Risingson · Massive Attack"))
		assert.Equal(t, []string{"Risingson"}, entryTitles(t, lists, "Late Night"))
	})
}

// TestAddToWaitsForDialogs covers the playlists the menu lists landing while a dialog shows.
//
// The menu does not open under the dialog, so none shows once the dialog closes.
func TestAddToWaitsForDialogs(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lists := newListsRig(t, designAlbums)
		r := lists.r

		playlist(t, lists, "Late Night")

		r.Click(r.Cell(lists.files.Listing[1].Title))
		listing := r.Update(r.Key(keymap.AddTo))
		require.NotNil(t, listing, "the key lists the playlists")

		r.Send(ask.ConfirmMsg{Yes: func() tea.Cmd { return nil }, Title: "Remove Late Night", Button: "Remove", Lines: nil})
		require.Contains(t, r.Frame(), "Remove Late Night", "a dialog shows")

		r.Run(listing)
		r.Press(keymap.Esc)
		require.NotContains(t, r.Frame(), "Remove Late Night", "the dialog closes")
		assert.False(t, menuShows(r), "the listing that landed under the dialog opened no menu")
	})
}

// TestAddToWheel covers the wheel over the Add to playlist menu, which moves its cursor as the
// arrow keys do.
func TestAddToWheel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lists := newListsRig(t, designAlbums)
		r := lists.r

		playlist(t, lists, "Road Trip 2026")
		playlist(t, lists, "Late Night")

		r.Click(r.Cell(lists.files.Listing[1].Title))
		r.Press(keymap.AddTo)
		require.True(t, menuShows(r))
		require.True(t, onCursor(t, r, "Late Night"))

		col, row := r.Cell("│ Late Night")
		r.Send(tea.MouseWheelMsg{X: col + 2, Y: row, Button: tea.MouseWheelDown, Mod: 0})
		assert.True(t, onCursor(t, r, "Road Trip 2026"), "the wheel moves the menu's cursor")
		assert.True(t, menuShows(r), "the menu stays open")
	})
}

// TestAddToClick covers a click on an entry of the Add to playlist menu, which adds to its
// playlist as enter does with the cursor on it.
func TestAddToClick(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lists := newListsRig(t, designAlbums)
		r := lists.r

		playlist(t, lists, "Road Trip 2026")
		playlist(t, lists, "Late Night")

		r.Click(r.Cell(lists.files.Listing[1].Title))
		r.Press(keymap.AddTo)
		require.True(t, menuShows(r))

		time.Sleep(time.Second)

		col, row := r.Cell("│ Road Trip 2026")
		r.Click(col+2, row)
		assert.False(t, menuShows(r), "the click closes the menu")
		assert.Len(t, entryTitles(t, lists, "Road Trip 2026"), 11, "the click adds the album")
	})
}

// TestAddToWheelElsewhere covers the wheel outside the open Add to playlist menu, which goes
// nowhere: the menu stays open and the view under it keeps its cursor.
func TestAddToWheelElsewhere(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lists := newListsRig(t, designAlbums)
		r := lists.r

		playlist(t, lists, "Late Night")

		r.Click(r.Cell(lists.files.Listing[1].Title))
		r.Press(keymap.AddTo)
		require.True(t, menuShows(r))
		require.True(t, onCursor(t, r, lists.files.Listing[1].Title))

		col, row := r.Cell(lists.files.Listing[12].Title)
		r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelDown, Mod: 0})
		assert.True(t, menuShows(r), "the menu stays open")
		assert.True(t, onCursor(t, r, lists.files.Listing[1].Title), "the list keeps its cursor")
	})
}

// TestAddToClosesOutOfBrowsing covers a window that draws no main panel, which closes the Add to
// playlist menu, so it does not show again once the main panel comes back.
func TestAddToClosesOutOfBrowsing(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lists := newListsRig(t, designAlbums)
		r := lists.r

		playlist(t, lists, "Late Night")

		r.Click(r.Cell(lists.files.Listing[1].Title))
		r.Press(keymap.AddTo)
		require.True(t, menuShows(r))

		r.Size(60, 12)
		r.Size(120, 36)
		assert.False(t, menuShows(r), "the mini layout closes the menu")
	})
}

// TestAddToRelists covers the views listing gofi's own playlists again once the menu adds to one.
//
// The Playlists view under the Now playing view counts the track the menu added to what plays,
// once the Now playing view closes over it.
func TestAddToRelists(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lists := newListsRig(t, designAlbums)
		r := lists.r

		playlist(t, lists, "Late Night")

		r.Send(live.StateMsg(playing(queue.ItemOf(localTrack("Angel")))))
		r.Press(panelview.TabPlaylists.Key())

		_, row := r.Cell("Late Night")
		before := r.Lines()[row]

		r.Press(keymap.NowPlaying, keymap.AddTo)
		require.True(t, menuShows(r))

		r.Press(keymap.Enter)
		require.Equal(t, []string{"Angel"}, entryTitles(t, lists, "Late Night"))

		r.Press(keymap.NowPlaying)
		_, row = r.Cell("Late Night")
		assert.NotEqual(t, before, r.Lines()[row], "the Playlists view lists the playlist again")
	})
}

// TestAddToNewPlaylist covers the menu's row that creates a playlist.
//
// The row opens the New playlist dialog, which creates the playlist and adds the track to it. esc
// and the menu's key close the menu with nothing added.
func TestAddToNewPlaylist(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lists := newListsRig(t, designAlbums)
		r := lists.r
		r.Press(keymap.Enter)

		r.Press(keymap.AddTo)
		require.True(t, menuShows(r))

		assert.True(t, onCursor(t, r, addto.NewPlaylistCopy), "the cursor is on the row that creates a playlist")

		r.Press(keymap.Esc)
		assert.False(t, menuShows(r))

		r.Press(keymap.AddTo, keymap.AddTo)
		assert.False(t, menuShows(r), "the menu's key closes it")

		r.Press(keymap.AddTo, "x")
		assert.True(t, menuShows(r), "other keys wait for the menu to close")

		r.Press(keymap.Enter)
		require.Contains(t, r.Frame(), "╭─ New playlist ─", "the New playlist dialog opens")
		r.Press("T", "r", "i", "p", keymap.Space, "H", "o", "p")
		r.Press(keymap.Enter)

		assert.Equal(t, []string{"Angel"}, entryTitles(t, lists, "Trip Hop"))
		assert.Equal(t, 1, toasts(r, addedPrefix+"Trip Hop", "Angel · Massive Attack"))
	})
}

// TestAddToRows covers what P adds from each kind of row.
//
// It covers these rows:
//   - the current item in the Now playing view.
//   - a station, which goes in no playlist and says so.
//   - a play in Recently played with no artist, which adds its title alone.
//   - the rows of Favorites, a track and an album.
//   - a favorite artist, which opens no menu.
//   - a favorite album of a source the TUI does not list, which opens no menu.
func TestAddToRows(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lists := newListsRig(t, designAlbums)
		r := lists.r

		_, err := stations.NewLibrary(r.Session.Store).
			AddStation(t.Context(), "Groove Salad", "https://groove.example/stream", stations.Details{})
		require.NoError(t, err)

		r.Press(panelview.TabRadio.Key(), keymap.Refresh)
		require.Contains(t, r.Frame(), "Groove Salad")
		r.Press(keymap.AddTo)
		assert.False(t, menuShows(r))
		assert.Equal(t, 1, toasts(r, "Not added", "Playlists keep no stations"))

		angel := queue.ItemOf(localTrack("Angel"))
		r.Send(live.StateMsg(playing(angel)))

		r.Press(keymap.NowPlaying, keymap.AddTo)
		require.True(t, menuShows(r), "the Now playing view adds what plays")
		r.Press(keymap.Esc, keymap.NowPlaying)

		playlist(t, lists, "Late Night")
		require.NoError(t, lists.plays.Record(t.Context(), &history.Heard{
			Started: time.Now(), StreamTitle: "", Heard: 30 * time.Second,
			Item: queue.Item{Source: source.LocalKey, Ref: angel.Ref, Title: "Angel"},
		}))

		r.Press(panelview.TabPlaylists.Key(), keymap.Down, keymap.Enter)
		require.Contains(t, r.Frame(), "gofi › Playlists › Recently played")
		r.Press(keymap.AddTo)
		require.True(t, menuShows(r))
		r.Press(keymap.Enter)
		assert.Equal(t, 1, toasts(r, addedPrefix+"Late Night", "Angel"), "a play adds its title alone")
		assert.Equal(t, []string{"Angel"}, entryTitles(t, lists, "Late Night"))

		favor(t, lists, favorites.FromAlbum(&catalog.Album{Source: "subsonic:404", Ref: "al", Title: "Gone"}))
		favor(t, lists, favorites.FromArtist(&catalog.Artist{Source: source.LocalKey, Ref: "Air", Name: "Air", Albums: 1}))
		favor(t, lists, favoriteTrackOf(t, &angel))
		favor(t, lists, favorites.FromAlbum(&lists.files.Listing[0]))

		// The first esc clears the toasts, and the second closes Recently played.
		r.Press(keymap.Esc, keymap.Esc, keymap.Up, keymap.Enter)
		require.Contains(t, r.Frame(), "gofi › Playlists › Favorites")
		require.True(t, onCursor(t, r, lists.files.Listing[0].Title))

		r.Press(keymap.AddTo)
		require.True(t, menuShows(r))
		r.Press(keymap.Enter)
		assert.Equal(t, 1, toasts(r, addedPrefix+"Late Night", lists.files.Listing[0].Title+" · 11 tracks"),
			"an album adds its tracks")

		r.Press(keymap.Down)
		require.True(t, onCursor(t, r, "Angel"))
		r.Press(keymap.AddTo)
		require.True(t, menuShows(r))
		r.Press(keymap.Enter)
		assert.Equal(t, 1, toasts(r, addedPrefix+"Late Night", "Angel · Massive Attack"), "a track adds itself")

		r.Press(keymap.Down)
		require.True(t, onCursor(t, r, "Air"))
		r.Press(keymap.AddTo)
		assert.False(t, menuShows(r), "an artist adds nothing")

		r.Press(keymap.Down)
		require.True(t, onCursor(t, r, "Gone"))
		r.Press(keymap.AddTo)
		assert.False(t, menuShows(r), "an album of a source the TUI does not list adds nothing")
	})
}

// TestAddToFails covers the failures of the menu.
//
// The playlists that do not list and an add that does not go through each show a toast. P on a
// TUI whose gofi keeps no playlists lists none, and enter in its menu adds nothing. The menu opens
// over no other menu.
func TestAddToFails(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		failing := func(files *library.AlbumsBrowser) source.Browser { return failingTracks{files} }
		lists := newListsRig(t, failing)
		r := lists.r

		r.Send(addto.ListedMsg{Err: errors.New("boom"), Names: nil})
		assert.Equal(t, 1, toasts(r, addFailedTitle, ask.LogBody))

		playlist(t, lists, "Nowhere")
		playlist(t, lists, "Late Night")

		r.Press(keymap.Esc)
		require.Zero(t, toasts(r, addFailedTitle, ask.LogBody), "esc clears the toasts")

		r.Press(keymap.AddTo)
		require.True(t, menuShows(r))
		r.Press(keymap.Enter)
		assert.Equal(t, 1, toasts(r, addFailedTitle, ask.LogBody), "an album whose tracks do not load adds nothing")
		assert.Empty(t, entryTitles(t, lists, "Late Night"))

		r.Press(keymap.Esc)
		require.Zero(t, toasts(r, addFailedTitle, ask.LogBody), "esc clears the toasts")

		r.Send(live.StateMsg(playing(queue.ItemOf(localTrack("Angel")))))
		r.Press(keymap.NowPlaying, keymap.AddTo)
		require.True(t, menuShows(r))
		require.Contains(t, r.Frame(), "│ Nowhere")

		nowhere, err := lists.own.Find(t.Context(), "Nowhere")
		require.NoError(t, err)
		_, err = lists.own.Delete(t.Context(), nowhere.ID, 0)
		require.NoError(t, err)

		r.Press(keymap.Down, keymap.Enter)
		assert.Equal(t, 1, toasts(r, addFailedTitle, ask.LogBody), "an add to a playlist that is gone adds nothing")

		_, err = lists.own.Find(t.Context(), "Nowhere")
		require.ErrorIs(t, err, playlists.ErrNoPlaylist)

		bare := filesRig(t, failingTracks{designFiles()}, func(*assembly.Options) {})
		assert.Nil(t, bare.Update(bare.Key(keymap.AddTo)), "a TUI whose gofi keeps no playlists lists none")
		assert.False(t, menuShows(bare))

		request := addto.AddRequest{
			Load:  func(context.Context) ([]queue.Item, error) { return nil, errors.New("gone") },
			Title: "Mezzanine", Artist: "", Album: true,
		}
		bare.Send(addto.ListedMsg{Err: nil, Request: request, Names: []string{"Late Night"}})
		require.True(t, menuShows(bare))
		assert.Nil(t, bare.Update(bare.Key(keymap.Enter)), "a TUI whose gofi keeps no playlists adds nothing")

		r.Press(keymap.NowPlaying, panelview.TabSources.Key(), keymap.New)
		require.Contains(t, r.Frame(), "│ Navidrome / Subsonic │", "the add source menu shows")
		r.Send(addto.ListedMsg{Err: nil, Request: request, Names: []string{"A"}})
		assert.False(t, menuShows(r), "the menu opens over no other menu")
	})
}
