// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/queue"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// queueMarkCol is the cell of the Queue view's marker at 120 columns, where the board shows the
// playing marker and the favorite's mark.
const queueMarkCol = 25

// queueRig returns the lists rig playing a queue of Angel, Teardrop and Groove Salad, a station
// the user added, with Angel current and the Queue view open.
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

	groove, err := stations.Add(t.Context(), r.db, "Groove Salad", "https://groove.example/stream")
	require.NoError(t, err)

	items := []playback.Item{
		localTrack("Angel").Item(), localTrack("Teardrop").Item(), stations.Item(groove.Name, groove.URL, "MP3", 128),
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

// TestQueueFavorite covers the favorite key on the Queue view: on a track, which marks it and
// says so, in its marker cell, again, which unmarks it, and on a station, which marks it as its
// station, while the playing entry keeps its playing marker.
func TestQueueFavorite(t *testing.T) {
	t.Parallel()

	r, items := queueRig(t)

	r.key(t, keymap.Down)
	r.key(t, "*")

	assert.True(t, r.m.view.marks.is(trackMark(items[1].Source, items[1].Ref)))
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
	assert.True(t, r.m.view.marks.is(trackMark(items[0].Source, items[0].Ref)))
}

// TestQueueMarksLoad covers the Queue view asking which of its entries are favorites as it
// opens: a track and a station marked by a command show their marks, and a stream of no station
// the user added is none.
func TestQueueMarksLoad(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)

	groove, err := stations.Add(t.Context(), r.db, "Groove Salad", "https://groove.example/stream")
	require.NoError(t, err)

	angel := localTrack("Angel").Item()
	fav, err := favorites.FromItem(&angel, favorites.KindTrack)
	require.NoError(t, err)
	r.favor(t, fav)
	r.favor(t, favorites.FromStation(&groove))

	items := []playback.Item{
		localTrack("Teardrop").Item(), angel, stations.Item(groove.Name, groove.URL, "MP3", 128),
		stations.Item("Dead Air", "https://dead.example/air", "MP3", 128),
	}

	queue := make([]playback.Entry, 0, len(items))
	for i := range items {
		queue = append(queue, playback.Entry{Item: items[i], ID: uint64(i + 1)})
	}

	drain(t, r.m, send(r.m, stateMsg(playback.State{
		Queue: queue, Current: 1, Status: playback.StatusPlaying, Volume: 1,
	})))
	assert.False(t, r.m.view.marks.is(streamMark(groove.URL)), "the queue is not asked about out of sight")

	r.key(t, tabQueue.key())

	assert.Equal(t, style.GlyphFavorite, queueMark(t, r.m, "Angel"))
	assert.Equal(t, style.GlyphFavorite, queueMark(t, r.m, "Groove Salad"))
	assert.Equal(t, " ", queueMark(t, r.m, "Dead Air"))
	assert.Nil(t, r.m.askStreams(r.favs), "each stream is asked about once")
}

// TestQueueAddTo covers the add to playlist key on the Queue view: a track opens the Add to
// playlist menu under its row, and a station adds nothing and says why.
func TestQueueAddTo(t *testing.T) {
	t.Parallel()

	r, items := queueRig(t)

	r.key(t, keymap.Down)
	r.key(t, keymap.AddTo)

	require.True(t, r.m.view.addTo.open)
	assert.Equal(t, "Teardrop", r.m.view.addTo.request.title)

	loaded, err := r.m.view.addTo.request.load(t.Context())
	require.NoError(t, err)
	assert.Equal(t, items[1].Ref, loaded[0].Ref)

	r.key(t, keymap.Esc)
	r.key(t, keymap.Down)
	r.key(t, keymap.AddTo)

	assert.False(t, r.m.view.addTo.open)
	assert.Contains(t, toastTitles(r.m), toastNoStationTitle+" | "+toastNoStationBody)
}

// TestQueueUnavailable covers a queue entry its source found cannot play: its row reads
// unavailable in place of its length, in text-dim, with its album cut short of it.
func TestQueueUnavailable(t *testing.T) {
	t.Parallel()

	r, items := queueRig(t)
	r.m.view.queue = queue.New(queue.Deps{Ctrl: r.m.ctrl, Call: r.m.call, Gone: func(key, ref string) sources.Availability {
		return heldIf(key == items[1].Source && ref == items[1].Ref)
	}})
	r.m.view.queue.Resize(panelHeight(r.m.height))
	r.m.view.queue.Open(&r.m.state)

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

// TestQueueKeys covers the keys the Queue view asks about while it shows: its tracks, and none
// of its streams, which askStreams finds as stations.
func TestQueueKeys(t *testing.T) {
	t.Parallel()

	angel := localTrack("Angel").Item()
	st := playback.State{Queue: []playback.Entry{
		{Item: angel, ID: 1}, {Item: stations.Item("Groove Salad", "https://groove.example/stream", "", 0), ID: 2},
	}}

	vw := view{tab: tabAlbums}
	assert.Empty(t, queueKeys(nil, &vw, &st))

	vw.tab = tabQueue
	assert.Equal(t, []favorites.Key{trackMark(angel.Source, angel.Ref)}, queueKeys(nil, &vw, &st))

	assert.Equal(t, favorites.Key{
		Source: sources.RadioKey, Ref: "https://groove.example/stream", Kind: favorites.KindStation,
	}, streamMark("https://groove.example/stream"))
}
