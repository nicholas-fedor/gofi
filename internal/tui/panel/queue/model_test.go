// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"context"
	"errors"
	"os"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/warm"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
)

// errRefused is the failure the mock controller reports when a test sets it.
var errRefused = errors.New("refused")

// TestMain points the home and XDG directories at a temporary directory, since the Queue view's
// rig tests open a session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// newTestState returns a Queue view state that reads st as its latest snapshot and drives a mock
// controller. Its calls run under the test's context and report failures as the model's call
// does. The panel is sized to show six entries.
//
// Parameters:
//   - t: the test.
//   - st: the playback state whose queue shows, which the test may change between calls.
//
// Returns:
//   - *State: the state.
//   - *mocks.MockPlayer: the controller, for setting the calls the test expects.
func newTestState(t *testing.T, st *playback.State) (*State, *mocks.MockPlayer) {
	t.Helper()

	ctrl := mocks.NewMockPlayer(t)
	ctx := t.Context()

	state := New(&view.Runtime{Player: ctrl, Call: func(fn func(ctx context.Context) error) tea.Cmd {
		return func() tea.Msg {
			err := fn(ctx)
			if err != nil {
				return ask.CallFailedMsg{Err: err}
			}

			return nil
		}
	}, State: func() *playback.State { return st }, Gone: nil})
	state.Resize(layout.Rect{Col: 0, Row: 0, Width: 0, Height: 6 + style.BorderCells + table.HeaderRows})

	return state, ctrl
}

// TestTab covers the Queue tab, which has no find and lists no source. The sidebar counts each
// source's albums while it shows.
func TestTab(t *testing.T) {
	t.Parallel()

	assert.Equal(t, view.Tab{
		Title: title, Icon: style.IconQueue, Find: catalog.KindAll, Count: sourcelist.CountAlbums,
		Number: view.TabQueue, Finds: false, Browses: false,
	}, Tab())
}

// TestHelp covers the keys the help overlay names for the view, the keys that change the queue.
func TestHelp(t *testing.T) {
	t.Parallel()

	state, _ := newTestState(t, &playback.State{})

	assert.Equal(t, keymap.Group{Title: "QUEUE", Entries: []keymap.Entry{
		{
			Caps: "K J", Text: "move",
			Keys: []string{
				keymap.MoveUp, keymap.MoveDown, keymap.MoveUpShift, keymap.MoveDownShift, keymap.MoveUpArrow,
				keymap.MoveDownArrow,
			},
		},
		{Caps: "x", Text: "remove", Keys: []string{keymap.Remove}},
		{Caps: "c", Text: "clear", Keys: []string{keymap.Clear}},
		{Caps: "S", Text: "shuffle", Keys: []string{keymap.ShuffleQueue, keymap.ShuffleQueueShift}},
	}}, state.Help())
}

// TestResize covers the visible rows following the panel height, as a page down shows them on a
// queue of 30 entries. A 29-row panel shows 25 entries below its header, so a page down from the
// first entry lands on the 26th. A panel too low for any row pages by none.
func TestResize(t *testing.T) {
	t.Parallel()

	st := playback.State{Queue: make([]queue.Entry, 30)}
	for i := range st.Queue {
		st.Queue[i].ID = uint64(i + 1)
	}

	state, _ := newTestState(t, &st)

	state.Resize(layout.Rect{Col: 0, Row: 0, Width: 0, Height: 29})
	state.Open()
	state.Key(keymap.PageDown, "")
	assert.Equal(t, 25, state.cursor.Position(&st))

	state.Resize(layout.Rect{Col: 0, Row: 0, Width: 0, Height: 3})
	state.Key(keymap.PageDown, "")
	assert.Equal(t, 25, state.cursor.Position(&st))
}

// TestFocused covers the row under the cursor, which the shared keys act on: none for an empty
// queue, and the entry under the cursor otherwise.
func TestFocused(t *testing.T) {
	t.Parallel()

	st := playback.State{}
	state, _ := newTestState(t, &st)

	assert.Nil(t, state.Open())

	_, ok := state.Focused()
	assert.False(t, ok, "an empty queue has no row")

	st = designtest.QueueState()
	state.Open()

	row, ok := state.Focused()
	require.True(t, ok)
	require.NotNil(t, row.Item)
	assert.Equal(t, st.Queue[state.cursor.Position(&st)].Item.Title, row.Item.Title)
	assert.Equal(t, favorites.KindTrack, row.Kind)

	_, took := state.Update(nil)
	assert.False(t, took, "the view sends no message of its own")
}

// TestWarms covers what the warms follow in the Queue view, which shows no playlist's detail:
//   - no row for an empty queue.
//   - the entry under the cursor otherwise.
func TestWarms(t *testing.T) {
	t.Parallel()

	st := playback.State{}
	state, _ := newTestState(t, &st)

	state.Open()
	assert.Equal(t, warm.Shown{}, state.Warms(), "an empty queue warms nothing")

	st = designtest.QueueState()
	state.Open()

	item := &st.Queue[state.cursor.Position(&st)].Item

	assert.Equal(t, warm.Shown{
		Row: warm.Target{Source: item.Source, Ref: item.Ref}, Opened: warm.Target{}, First: warm.Target{}, Loaded: false,
	}, state.Warms())
}

// TestMarked covers the keys the view asks the favorites about: a track's as a track, and a radio
// stream's under its address.
func TestMarked(t *testing.T) {
	t.Parallel()

	angel := queue.Item{Source: source.LocalKey, Ref: "angel.flac", Title: "Angel"}
	st := playback.State{Queue: []queue.Entry{
		{Item: angel, ID: 1}, {Item: stations.Item("Groove Salad", "https://groove.example/stream", "", 0), ID: 2},
	}}
	state, _ := newTestState(t, &st)

	state.Open()

	assert.Equal(t, []favorites.Key{
		favorites.TrackKey(source.LocalKey, "angel.flac"), favorites.StreamKey("https://groove.example/stream"),
	}, state.Marked(nil))
	assert.Nil(t, state.Art(layout.Rect{}))
	assert.Equal(t, []string{title}, state.Crumbs())
	assert.False(t, state.Menu())
	assert.False(t, state.Typing())
}
