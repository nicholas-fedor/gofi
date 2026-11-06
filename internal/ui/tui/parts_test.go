// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/marks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/ui/tui/view/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/queue"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// boardQueueState returns the Queue view state the Queue board shows: opened on the playing
// entry, then moved down twice to Black Milk.
//
// Parameters:
//   - t: the test.
//   - st: the board's playback state.
//   - height: the panel height, border included.
//
// Returns:
//   - *queue.State: the state.
func boardQueueState(t *testing.T, st *playback.State, height int) *queue.State {
	t.Helper()

	state := queue.New(&tuiview.Runtime{
		Player: nil, Call: nil, State: func() *playback.State { return st }, Gone: nil,
	})
	state.Resize(layout.Rect{Col: 0, Row: 0, Width: 0, Height: height})
	state.Open()

	for range designtest.QueueCursor - designtest.QueuePlaying {
		_, handled := state.Key("down", "")
		require.True(t, handled)
	}

	return state
}

// queueBoardMarks returns the marks of the Queue board: Black Milk, Glory Box and Kelly Watch
// the Stars are favorites.
//
// Parameters:
//   - st: the board's playback state.
//
// Returns:
//   - marks.Marks: the marks.
func queueBoardMarks(st *playback.State) marks.Marks {
	favs := marks.New()

	for _, entry := range st.Queue {
		if slices.Contains(designtest.QueueFavorites, entry.Item.Title) {
			favs.Set(favorites.TrackKey(entry.Item.Source, entry.Item.Ref), true)
		}
	}

	return favs
}

// TestQueueZones covers the Queue view. A click selects an entry, and the wheel moves the cursor. A
// double-click plays an entry. The toolbar's buttons do what their keys do. They shuffle the
// entries up next and change the repeat mode. They also clear the queue.
func TestQueueZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.clickText(t, "≡ Queue", 0)
	require.Equal(t, tabQueue, r.m.view.tab)

	r.clickText(t, "Black Milk", 0)
	assert.Equal(t, 2, r.m.view.queue.Position(&r.m.state))

	col, row := r.cellOf(t, "Black Milk", 0)
	r.wheel(t, col, row, tea.MouseWheelDown)
	assert.Equal(t, 3, r.m.view.queue.Position(&r.m.state))

	mock.InOrder(
		r.ctrl.EXPECT().Jump(mock.Anything, uint64(5)).Return(nil).Once(),
		r.ctrl.EXPECT().Reshuffle(mock.Anything).Return(nil).Once(),
		r.ctrl.EXPECT().SetRepeat(mock.Anything, playback.RepeatOne).Return(nil).Once(),
		r.ctrl.EXPECT().Clear(mock.Anything).Return(nil).Once(),
	)

	col, row = r.cellOf(t, "Group Four", 0)
	r.doubleClick(t, col, row)

	r.clickText(t, style.GlyphShuffle+" Shuffle", 0)
	r.clickText(t, style.GlyphRepeat+" Repeat", 0)
	r.clickText(t, " Clear ", 0)
}

// queueMarkCol is the cell of the Queue view's marker at 120 columns, where the board shows the
// playing marker and the favorite's mark.
const queueMarkCol = 25

// queueRig returns the lists rig playing a queue of Angel, Teardrop and Groove Salad, a station the
// user added. Angel is current, and the Queue view is open.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *listsRig: the rig.
//   - []playback.Item: the queue's items, in play order.
func queueRig(t *testing.T) (*listsRig, []playback.Item) {
	t.Helper()

	r := newListsRig(t)

	groove, err := stations.NewLibrary(r.db).AddStation(t.Context(), "Groove Salad", "https://groove.example/stream", stations.Details{})
	require.NoError(t, err)

	items := []playback.Item{
		playback.ItemOf(localTrack("Angel")), playback.ItemOf(localTrack("Teardrop")), stations.Item(groove.Name, groove.URL, "MP3", 128),
	}

	queue := make([]playback.Entry, 0, len(items))
	for i := range items {
		queue = append(queue, playback.Entry{Item: items[i], ID: uint64(i + 1)})
	}

	drain(t, r.m, send(r.m, stateMsg(playback.State{
		Queue: queue, Current: 1, Status: playback.StatusPlaying, Volume: 1,
	})))
	r.key(t, tabQueue.key())
	require.Equal(t, tabQueue, r.m.view.tab)

	return r, items
}

// queueMark returns the marker cell of the Queue view's row that shows a title.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//   - title: the row's title.
//
// Returns:
//   - string: the cell.
func queueMark(t *testing.T, m *Model, title string) string {
	t.Helper()

	for _, row := range splitFrame(m) {
		if cells := []rune(row); strings.Contains(row, title) && len(cells) > queueMarkCol && cells[0] == '│' {
			if strings.Contains(string(cells[queueMarkCol:]), "  "+title) {
				return string(cells[queueMarkCol])
			}
		}
	}

	require.Failf(t, "no row", "the Queue view shows no row of %s", title)

	return ""
}

// TestQueueFavorite covers the favorite key on the Queue view. On a track it marks the track in its
// marker cell and says so. Pressed again, it unmarks the track. On a station it marks the entry as
// its station. The playing entry keeps its playing marker throughout.
func TestQueueFavorite(t *testing.T) {
	t.Parallel()

	r, items := queueRig(t)

	r.key(t, keymap.Down)
	r.key(t, "*")

	assert.True(t, r.m.view.marks.Is(favorites.TrackKey(items[1].Source, items[1].Ref)))
	assert.Contains(t, toastTitles(r.m), toastFavoredTitle+" | Teardrop · Massive Attack")
	assert.Equal(t, style.GlyphFavorite, queueMark(t, r.m, "Teardrop"))

	r.key(t, "*")
	assert.Contains(t, toastTitles(r.m), toastUnfavoredTitle+" | Teardrop · Massive Attack")
	assert.Equal(t, " ", queueMark(t, r.m, "Teardrop"))

	r.key(t, keymap.Down)
	r.key(t, "*")

	station, err := r.favs.Station(t.Context(), "Groove Salad")
	require.NoError(t, err)

	found, err := r.favs.Is(t.Context(), []favorites.Key{station.Key()})
	require.NoError(t, err)
	assert.True(t, found[station.Key()], "a queued stream is its station")
	assert.Equal(t, style.GlyphFavorite, queueMark(t, r.m, "Groove Salad"))

	r.key(t, keymap.Up)
	r.key(t, keymap.Up)
	r.key(t, "*")
	assert.Equal(t, style.GlyphPlaying, queueMark(t, r.m, "Angel"), "the playing marker wins")
	assert.True(t, r.m.view.marks.Is(favorites.TrackKey(items[0].Source, items[0].Ref)))
}

// TestQueueMarksLoad covers the Queue view asking which of its entries are favorites as it
// opens: a track and a station marked by a command show their marks, and a stream of no station
// the user added is none.
func TestQueueMarksLoad(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)

	groove, err := stations.NewLibrary(r.db).AddStation(t.Context(), "Groove Salad", "https://groove.example/stream", stations.Details{})
	require.NoError(t, err)

	angel := playback.ItemOf(localTrack("Angel"))
	fav, err := favorites.FromItem(&angel, favorites.KindTrack)
	require.NoError(t, err)
	r.favor(t, fav)
	r.favor(t, favorites.FromStation(&groove))

	items := []playback.Item{
		playback.ItemOf(localTrack("Teardrop")), angel, stations.Item(groove.Name, groove.URL, "MP3", 128),
		stations.Item("Dead Air", "https://dead.example/air", "MP3", 128),
	}

	queue := make([]playback.Entry, 0, len(items))
	for i := range items {
		queue = append(queue, playback.Entry{Item: items[i], ID: uint64(i + 1)})
	}

	drain(t, r.m, send(r.m, stateMsg(playback.State{
		Queue: queue, Current: 1, Status: playback.StatusPlaying, Volume: 1,
	})))
	assert.False(t, r.m.view.marks.Is(favorites.StreamKey(groove.URL)), "the queue is not asked about out of sight")

	r.key(t, tabQueue.key())

	assert.Equal(t, style.GlyphFavorite, queueMark(t, r.m, "Angel"))
	assert.Equal(t, style.GlyphFavorite, queueMark(t, r.m, "Groove Salad"))
	assert.Equal(t, " ", queueMark(t, r.m, "Dead Air"))
	assert.Nil(t, r.m.view.marks.AskStreams(r.favs, queuedStreams(&r.m.view, &r.m.state), r.m.run),
		"each stream is asked about once")
}

// TestQueueAddTo covers the add to playlist key on the Queue view: a track opens the Add to
// playlist menu under its row, and a station adds nothing and says why.
func TestQueueAddTo(t *testing.T) {
	t.Parallel()

	r, items := queueRig(t)

	r.key(t, keymap.Down)
	r.key(t, keymap.AddTo)

	require.True(t, r.m.view.addTo.Showing())
	assert.Equal(t, "Teardrop", r.m.view.addTo.Request().Title)

	loaded, err := r.m.view.addTo.Request().Load(t.Context())
	require.NoError(t, err)
	assert.Equal(t, items[1].Ref, loaded[0].Ref)

	r.key(t, keymap.Esc)
	r.key(t, keymap.Down)
	r.key(t, keymap.AddTo)

	assert.False(t, r.m.view.addTo.Showing())
	assert.Contains(t, toastTitles(r.m), toastNoStationTitle+" | "+toastNoStationBody)
}

// TestQueueUnavailable covers a queue entry its source found cannot play. Its row reads unavailable
// in text-dim in place of its length, with its album cut short of it.
func TestQueueUnavailable(t *testing.T) {
	t.Parallel()

	r, items := queueRig(t)
	r.m.view.queue = queue.New(&tuiview.Runtime{
		Player: r.m.ctrl, Call: r.m.call, State: r.m.snapshot,
		Gone: func(key, ref string) media.Availability {
			return heldIf(key == items[1].Source && ref == items[1].Ref)
		},
	})
	r.m.view.register(tabQueue, r.m.view.queue)
	r.m.view.queue.Resize(mainPanelRect(r.m.width, r.m.height))
	r.m.view.queue.Open()

	frame := render(r.m.width, r.m.height, &r.m.state, &r.m.view, &r.m.palette)
	rows := strings.Split(frame.Plain(), "\n")

	at := -1

	for i, row := range rows {
		if strings.Contains(row, "  2  Teardrop") {
			at = i
		}
	}

	require.GreaterOrEqual(t, at, 0)
	assert.Contains(t, rows[at], table.Unavailable+" │")
	assert.NotContains(t, rows[at], "5:00")

	col := strings.Index(rows[at], "Teardrop")
	dim := r.m.palette.Dim
	assert.Equal(t, dim.FG, frame.StyleAt(len([]rune(rows[at][:col])), at).FG, "the row dims")
}

// pingMsg is a message only the test's part takes.
type pingMsg struct{}

// TestParts covers the tabs' registered parts. Registering one makes it its tab's part. A resize
// fits each part to the main panel. A message goes to the parts in turn until one takes it, and
// none takes one that is no part's.
func TestParts(t *testing.T) {
	t.Parallel()

	part := viewmocks.NewMockView(t)
	vw := view{tabs: tabSpecs()}
	area := layout.Rect{Col: 24, Row: 2, Width: 96, Height: 29}

	vw.register(tabRadio, part)
	assert.Equal(t, part, vw.spec(tabRadio).part)

	part.EXPECT().Resize(area).Return(nil).Once()
	assert.Nil(t, vw.resizeParts(area))

	part.EXPECT().Update(pingMsg{}).Return(nil, true).Once()
	part.EXPECT().Update(mock.Anything).Return(nil, false).Once()

	_, took := vw.partsMsg(pingMsg{})
	assert.True(t, took)

	_, took = vw.partsMsg(tea.KeyPressMsg{})
	assert.False(t, took)
}

// TestPartMenuKeys covers the keys while the open tab's part shows a menu. The menu takes them
// ahead of the global keys, so the playback keys do nothing, and leaves the quit keys to them. A
// source chosen in the Tracks view's menu becomes the active one, and the view lists it.
func TestPartMenuKeys(t *testing.T) {
	t.Parallel()

	m, _ := menuModel(t)

	drain(t, m, send(m, keyRune('3')))
	drain(t, m, send(m, ctrlKey('s')))
	require.NotNil(t, m.view.menuPart())
	assert.True(t, m.view.menuOpen())

	assert.Nil(t, press(t, m, keyRune('n')), "the menu takes the playback keys")
	assert.Nil(t, press(t, m, keyCode(tea.KeyTab)), "and the focus keys")

	drain(t, m, send(m, keyCode(tea.KeyDown)))
	drain(t, m, send(m, keyCode(tea.KeyEnter)))

	assert.Nil(t, m.view.menuPart())

	active, ok := m.lineup.active()
	require.True(t, ok)
	assert.Equal(t, "server:1", active.Key)
	assert.Equal(t, "server 1", m.view.tracks.Source())

	drain(t, m, send(m, ctrlKey('s')))
	assert.Equal(t, tea.QuitMsg{}, press(t, m, keyRune('q')))
}

// TestPartMenuPointer covers the pointer while the open tab's part shows a menu. The part takes
// every click and wheel step: the wheel moves the menu's cursor, a click on an entry chooses it,
// and a click elsewhere only closes the menu.
func TestPartMenuPointer(t *testing.T) {
	t.Parallel()

	r := rigOver(t, 120, 36, &designtest.TracksBrowser{
		Browser: listingBrowser(source.LocalKey, 30, 30), Err: nil, Listing: designtest.BoardTracks(), Queries: nil,
		Total: designtest.TracksTotal,
	}, nil)

	r.clickText(t, "♪ Tracks", 0)
	r.clickText(t, "Local ▾", 0)
	require.NotNil(t, r.m.view.menuPart())

	col, row := r.cellOf(t, "Reckoner", 0)
	r.click(t, col, row)
	assert.Nil(t, r.m.view.menuPart(), "a click elsewhere closes the menu")
	assert.Zero(t, r.m.view.tracks.Cursor(), "and does nothing else")

	r.clickText(t, "Local ▾", 0)

	names := r.m.lineup.all()
	require.Greater(t, len(names), 1)

	col, row = r.cellOf(t, names[1].Name, fullTop)
	r.wheel(t, col, row, tea.MouseWheelDown)
	r.click(t, col, row)

	assert.Nil(t, r.m.view.menuPart())

	active, ok := r.m.lineup.active()
	require.True(t, ok)
	assert.Equal(t, names[1].Key, active.Key)
}

// TestActivateSource covers a view's ask for another active source: by its key, or by a step
// through the sources. A step of none, and the source that is active already, change nothing.
func TestActivateSource(t *testing.T) {
	t.Parallel()

	m, _ := menuModel(t)
	_, gen := m.lineup.generation()

	assert.Nil(t, m.activateSource(tuiview.ActivateSourceMsg{Key: "", Step: 0}))
	assert.Nil(t, m.activateSource(tuiview.ActivateSourceMsg{Key: source.LocalKey, Step: 0}))

	_, same := m.lineup.generation()
	assert.Equal(t, gen, same)

	drain(t, m, m.activateSource(tuiview.ActivateSourceMsg{Key: "server:2", Step: 0}))

	active, _ := m.lineup.active()
	assert.Equal(t, "server:2", active.Key)

	drain(t, m, m.activateSource(tuiview.ActivateSourceMsg{Key: "", Step: -1}))

	active, _ = m.lineup.active()
	assert.Equal(t, "server:1", active.Key)
}
