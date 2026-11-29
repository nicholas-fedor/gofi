// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue_test

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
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
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// kept is what the Queue view's tests keep in a database of their own: gofi's own playlists, the
// favorites and the stations.
type kept struct {
	// own keeps gofi's own playlists.
	own *playlists.Library
	// favs keeps the favorites.
	favs *favorites.Library
	// stations keeps the stations the user added.
	stations *stations.Library
}

// heldTrack is what the local files say of which tracks play.
//
// Every track plays but one.
type heldTrack struct {
	// ref is the track that cannot play.
	ref string
}

// The local files tell the Queue view which tracks play.
var _ source.AvailabilityChecker = heldTrack{}

// Queue view test copy.
const (
	// favoredTitle is the title of the toast for a favorite marked.
	favoredTitle = "Added to favorites"
	// unfavoredTitle is the title of the toast for a favorite unmarked.
	unfavoredTitle = "Removed from favorites"
	// noStationTitle is the title of the toast for a station that goes in no playlist.
	noStationTitle = "Not added"
	// noStationBody says why a station goes in no playlist.
	noStationBody = "Playlists keep no stations"
	// teardropBody names Teardrop in a toast.
	teardropBody = "Teardrop · Massive Attack"
	// mix is the name of the playlist the user keeps.
	mix = "Mix"
)

// queueMarkCol is the cell of the Queue view's marker at 120 columns, where the board shows the
// playing marker and the favorite's mark.
const queueMarkCol = 25

// Availability reports the held track as unavailable and every other track as available.
//
// Parameters:
//   - ref: the track.
//
// Returns:
//   - catalog.Availability: [catalog.Unavailable] for the held track, [catalog.Available] for
//     any other.
func (h heldTrack) Availability(ref string) catalog.Availability {
	if ref == h.ref {
		return catalog.Unavailable
	}

	return catalog.Available
}

// TestQueueZones covers the mouse on the Queue view.
//
// A click selects an entry, and the wheel moves the cursor. A double-click plays an entry. The
// toolbar's buttons do what their keys do. They shuffle the entries up next and change the repeat
// mode. They also clear the queue.
func TestQueueZones(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		st := designtest.State()

		r := rig.New(t, &rig.Config{})
		r.Size(120, 36)
		r.Send(live.StateMsg(st))

		clickText(r, "≡ Queue")
		require.Contains(t, r.Frame(), "╭─ Queue ", "the Queue view shows")

		clickText(r, "Black Milk")
		assert.Equal(t, st.Queue[2].Item.Title, focused(t, r, &st))

		col, row := r.Cell("Black Milk")
		r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelDown, Mod: 0})
		assert.Equal(t, st.Queue[3].Item.Title, focused(t, r, &st))

		mock.InOrder(
			r.Ctrl.EXPECT().Jump(mock.Anything, uint64(5)).Return(nil).Once(),
			r.Ctrl.EXPECT().Reshuffle(mock.Anything).Return(nil).Once(),
			r.Ctrl.EXPECT().SetRepeat(mock.Anything, queue.RepeatOne).Return(nil).Once(),
			r.Ctrl.EXPECT().Clear(mock.Anything).Return(nil).Once(),
		)

		col, row = r.Cell("Group Four")
		time.Sleep(time.Second)
		r.Click(col, row)
		time.Sleep(100 * time.Millisecond)
		r.Click(col, row)

		clickText(r, style.GlyphShuffle+" Shuffle")
		clickText(r, style.GlyphRepeat+" Repeat")
		clickText(r, " Clear ")
	})
}

// TestQueueFavorite covers the favorite key on the Queue view.
//
// On a track it marks the track in its marker cell and says so. Pressed again, it unmarks the
// track. On a station it marks the entry as its station. The playing entry keeps its playing
// marker throughout.
func TestQueueFavorite(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, lib, items := queueRig(t, nil)

		r.Press(keymap.Down, keymap.Favorite)

		assert.True(t, isFavorite(t, lib, favorites.TrackKey(items[1].Source, items[1].Ref)))
		assert.Contains(t, r.Toasts(), rig.Toast{Title: favoredTitle, Body: teardropBody})
		assert.Equal(t, style.GlyphFavorite, queueMark(t, r, "Teardrop"))

		r.Press(keymap.Favorite)
		assert.Contains(t, r.Toasts(), rig.Toast{Title: unfavoredTitle, Body: teardropBody})
		assert.Equal(t, " ", queueMark(t, r, "Teardrop"))

		r.Press(keymap.Down, keymap.Favorite)

		station, err := lib.favs.Station(t.Context(), "Groove Salad")
		require.NoError(t, err)

		found, err := lib.favs.Is(t.Context(), []favorites.Key{station.Key()})
		require.NoError(t, err)
		assert.True(t, found[station.Key()], "a queued stream is its station")
		assert.Equal(t, style.GlyphFavorite, queueMark(t, r, "Groove Salad"))

		require.NotContains(t, playerTitle(t, r), "Angel "+style.GlyphFavorite)

		r.Press(keymap.Up, keymap.Up, keymap.Favorite)
		assert.Equal(t, style.GlyphPlaying, queueMark(t, r, "Angel"), "the playing marker wins")
		assert.True(t, isFavorite(t, lib, favorites.TrackKey(items[0].Source, items[0].Ref)))
		assert.Contains(t, playerTitle(t, r), "Angel "+style.GlyphFavorite, "the player marks the favorite")
	})
}

// TestQueueAddTo covers the add to playlist key on the Queue view.
//
// A track opens the Add to playlist menu under its row, and esc closes it. The menu adds the
// track to the playlist and says so. A station adds nothing and says why.
func TestQueueAddTo(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, lib, items := queueRig(t, nil)

		_, err := lib.own.Create(t.Context(), mix)
		require.NoError(t, err)

		r.Press(keymap.Down, keymap.AddTo)

		_, at := r.Cell("Teardrop")
		lines := r.Lines()
		require.Greater(t, len(lines), at+1)
		require.Contains(t, lines[at+1], "╭─ Add to playlist ─", "the menu hangs under the row")

		r.Press(keymap.Esc)
		assert.NotContains(t, r.Frame(), "Add to playlist", "esc closes the menu")

		r.Press(keymap.AddTo, keymap.Enter)
		assert.Contains(t, r.Toasts(), rig.Toast{Title: "Added to " + mix, Body: teardropBody}, "the menu adds Teardrop")

		playlist, err := lib.own.Find(t.Context(), mix)
		require.NoError(t, err)

		loaded, err := lib.own.Entries(t.Context(), playlist.ID, catalog.ListQuery{Offset: 0, Limit: 0})
		require.NoError(t, err)
		require.Len(t, loaded.Items, 1)
		assert.Equal(t, items[1].Ref, loaded.Items[0].Item.Ref)

		r.Press(keymap.Down, keymap.AddTo)

		assert.NotContains(t, r.Frame(), "Add to playlist", "a station opens no menu")
		assert.Contains(t, r.Toasts(), rig.Toast{Title: noStationTitle, Body: noStationBody})
	})
}

// TestQueueMarksLoad covers the Queue view asking which of its entries are favorites as it opens.
//
// Angel is marked through a command, and Groove Salad is marked while the view is out of sight.
// Both show their marks. A stream of no station the user added is none. Each entry is asked about
// once, so a favorite removed behind the TUI keeps its mark.
func TestQueueMarksLoad(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, lib, groove := keptRig(t, nil)

		angel := queue.ItemOf(localTrack("Angel"))
		fav, err := favorites.FromItem(&angel, favorites.KindTrack)
		require.NoError(t, err)

		_, err = lib.favs.Add(t.Context(), &fav)
		require.NoError(t, err)
		r.Send(ask.ChangedMsg{Kind: changes.KindFavorites})

		play(r, []queue.Item{
			queue.ItemOf(localTrack("Teardrop")), angel, stations.Item(groove.Name, groove.URL, "MP3", 128),
			stations.Item("Dead Air", "https://dead.example/air", "MP3", 128),
		})
		require.NotContains(t, r.Frame(), "╭─ Queue ", "another view shows")

		station := favorites.FromStation(&groove)
		_, err = lib.favs.Add(t.Context(), &station)
		require.NoError(t, err)

		openQueue(t, r)

		assert.Equal(t, style.GlyphFavorite, queueMark(t, r, "Angel"))
		assert.Equal(t, style.GlyphFavorite, queueMark(t, r, "Groove Salad"), "the queue is not asked about out of sight")
		assert.Equal(t, " ", queueMark(t, r, "Dead Air"))

		_, err = lib.favs.Remove(t.Context(), station.Key())
		require.NoError(t, err)

		r.Press(keymap.Down)
		assert.Equal(t, style.GlyphFavorite, queueMark(t, r, "Groove Salad"), "each entry is asked about once")
	})
}

// TestQueueUnavailable covers a queue entry its source found cannot play.
//
// Its row reads unavailable in text-dim in place of its length, with its album cut short of it.
func TestQueueUnavailable(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _, _ := queueRig(t, heldTrack{ref: localTrack("Teardrop").Ref})

		lines, rows := r.Lines(), r.Rows()
		_, at := r.Cell("  2  Teardrop")

		assert.Contains(t, lines[at], table.Unavailable+" │")
		assert.NotContains(t, lines[at], "5:00")

		pal := designtest.Palette(t)
		assert.Equal(t, designtest.StyleCode(t, pal.Dim), designtest.StyleAt(t, rows[at], "Teardrop"), "the row dims")
	})
}

// queueRig returns a rig that plays a queue and shows it in the Queue view at 120x36.
//
// The queue holds Angel, Teardrop and Groove Salad, a station the user added. Angel is current.
// It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - avail: what the local files say of which tracks play, or nil when every track plays.
//
// Returns:
//   - *rig.Rig: the rig.
//   - *kept: the libraries it keeps the queue's entries in.
//   - []queue.Item: the queue's items, in play order.
func queueRig(t *testing.T, avail source.AvailabilityChecker) (*rig.Rig, *kept, []queue.Item) {
	t.Helper()

	r, lib, groove := keptRig(t, avail)

	items := []queue.Item{
		queue.ItemOf(localTrack("Angel")), queue.ItemOf(localTrack("Teardrop")),
		stations.Item(groove.Name, groove.URL, "MP3", 128),
	}

	play(r, items)
	openQueue(t, r)

	return r, lib, items
}

// keptRig returns a rig at 120x36 over libraries in a database of the test's own.
//
// Groove Salad is a station the user added. The rig holds timers, so a toast stays up while the
// test reads the frame. It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - avail: what the local files say of which tracks play, or nil when every track plays.
//
// Returns:
//   - *rig.Rig: the rig.
//   - *kept: the libraries.
//   - stations.Station: Groove Salad.
func keptRig(t *testing.T, avail source.AvailabilityChecker) (*rig.Rig, *kept, stations.Station) {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	lib := &kept{own: playlists.NewLibrary(db, queuetest.Empty), favs: favorites.NewLibrary(db, queuetest.Empty), stations: stations.NewLibrary(db)}

	groove, err := lib.stations.AddStation(
		t.Context(), "Groove Salad", "https://groove.example/stream", stations.Details{},
	)
	require.NoError(t, err)

	files := rig.Over(rig.ListingBrowser(source.LocalKey, 0, 0))
	files[0].Avail = avail

	r := rig.New(t, &rig.Config{
		Settings: nil,
		Options: func(opts *assembly.Options) {
			opts.Playlists, opts.Favorites, opts.History = lib.own, lib.favs, history.NewLog(db)
			opts.Radio = assembly.RadioOptions{Stations: lib.stations, Listing: lib.stations, Directory: nil, Picks: nil}
		},
		Sources:    files,
		HoldTimers: true,
	})
	r.Size(120, 36)

	return r, lib, groove
}

// play hands the TUI a playback state that queues items, the first of them current and playing.
//
// Parameters:
//   - r: the rig.
//   - items: the queue's items, in play order.
func play(r *rig.Rig, items []queue.Item) {
	queued := make([]queue.Entry, 0, len(items))
	for i := range items {
		queued = append(queued, queue.Entry{Item: items[i], ID: uint64(i + 1)})
	}

	r.Send(live.StateMsg(playback.State{Queue: queued, Current: 1, Status: playback.StatusPlaying, Volume: 1}))
}

// openQueue opens the Queue view by its key, and fails the test when it does not show.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
func openQueue(t *testing.T, r *rig.Rig) {
	t.Helper()

	r.Press(panelview.TabQueue.Key())
	require.Contains(t, r.Frame(), "╭─ Queue ", "the Queue view shows")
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

// clickText clicks the first cell of the first place text shows, a second after the last click so
// the two never pair as a double-click.
//
// Parameters:
//   - r: the rig.
//   - text: the text.
func clickText(r *rig.Rig, text string) {
	col, row := r.Cell(text)

	time.Sleep(time.Second)
	r.Click(col, row)
}

// focused returns the title of the one entry of st whose row the Queue view draws as the cursor
// row.
//
// The cursor row shows its title in the cursor's bold. It fails the test when no row or more than
// one is.
//
// Parameters:
//   - t: the test.
//   - r: the rig, which shows the Queue view.
//   - st: the playback state the Queue view lists.
//
// Returns:
//   - string: the title.
func focused(t *testing.T, r *rig.Rig, st *playback.State) string {
	t.Helper()

	pal := designtest.Palette(t)
	cursor := designtest.StyleCode(t, pal.CursorBold)
	lines, rows := r.Lines(), r.Rows()

	var titles []string

	for i, entry := range st.Queue {
		title := entry.Item.Title
		for at, line := range lines {
			if strings.Contains(line, strconv.Itoa(i+1)+"  "+title) && designtest.StyleAt(t, rows[at], title) == cursor {
				titles = append(titles, title)
			}
		}
	}

	require.Len(t, titles, 1, "one entry is under the cursor")

	return titles[0]
}

// queueMark returns the marker cell of the Queue view's row that shows a title.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - title: the row's title.
//
// Returns:
//   - string: the cell.
func queueMark(t *testing.T, r *rig.Rig, title string) string {
	t.Helper()

	for _, row := range r.Lines() {
		if cells := []rune(row); strings.Contains(row, title) && len(cells) > queueMarkCol && cells[0] == '│' {
			if strings.Contains(string(cells[queueMarkCol:]), "  "+title) {
				return string(cells[queueMarkCol])
			}
		}
	}

	require.Failf(t, "no row", "the Queue view shows no row of %s", title)

	return ""
}

// playerTitle returns the row of the frame that shows the player's title, the first row below
// the top border of the Now playing panel.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - string: the row, as plain text.
func playerTitle(t *testing.T, r *rig.Rig) string {
	t.Helper()

	lines := r.Lines()
	_, at := r.Cell("╭─ Now playing ")
	require.Greater(t, len(lines), at+1)

	return lines[at+1]
}

// isFavorite reports whether the favorites keep a key.
//
// Parameters:
//   - t: the test.
//   - lib: the libraries.
//   - key: the key.
//
// Returns:
//   - bool: whether the key is a favorite.
func isFavorite(t *testing.T, lib *kept, key favorites.Key) bool {
	t.Helper()

	found, err := lib.favs.Is(t.Context(), []favorites.Key{key})
	require.NoError(t, err)

	return found[key]
}
