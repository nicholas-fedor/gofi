// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
)

// warmTarget names one item to warm.
type warmTarget struct {
	// key is the item's source.
	key string
	// ref is the item.
	ref string
}

// warmRun is one warm in flight.
type warmRun struct {
	// cancel ends it, or is nil while none runs.
	cancel context.CancelFunc
	// target is what it warms.
	target warmTarget
}

// warmState readies the item the listener is likely to play next, so it starts sooner: the row
// that rests under the cursor for [warmDwell], in the views that list items of a source that
// warms them, and the first entry of a playlist of such a source as its detail opens. A cursor
// that moves on cancels the dwell and the warm of the row it left, so a burst of moves warms
// the last row alone, and a detail that closes cancels the warm of its first entry. A warm plays
// nothing, and its outcome only redraws the rows, since a video found unavailable then dims.
//
// It holds no lock, so only the update loop may use it.
type warmState struct {
	// since is when the row under the cursor came to rest there, by the model's clock.
	since time.Time
	// row is the warm of the row under the cursor.
	row warmRun
	// first is the warm of an open playlist's first entry.
	first warmRun
	// want is the row the dwell waits on, or the zero target for none.
	want warmTarget
	// opened is the playlist whose first entry was warmed, as its source and Ref.
	opened warmTarget
	// gen numbers the dwells, so the end of one the cursor left is dropped.
	gen uint64
}

// warmDueMsg ends a dwell.
type warmDueMsg struct {
	// gen is the dwell's number.
	gen uint64
}

// warmedMsg ends a warm.
type warmedMsg struct {
	// err is why the warm failed, or nil. It changes nothing but what the source knows of the
	// item, which the rows show, so the model drops it.
	err error
	// target is what it warmed.
	target warmTarget
}

// warmDwell is how long a row rests under the cursor before it warms.
const warmDwell = 400 * time.Millisecond

// newWarmState returns the warms of a model that has warmed nothing.
//
// Returns:
//   - warmState: the state.
func newWarmState() warmState {
	none := warmTarget{key: "", ref: ""}

	return warmState{
		since: time.Time{}, row: warmRun{cancel: nil, target: none}, first: warmRun{cancel: nil, target: none},
		want: none, opened: none, gen: 0,
	}
}

// followWarm keeps the warms in step with what the frame shows, after every message: it warms
// the first entry of a playlist whose detail just loaded, cancels that warm once the detail
// closes, and starts the dwell of the row under the cursor when it changed, canceling the warm
// of the row it left.
//
// Returns:
//   - tea.Cmd: the warm of the first entry, the dwell, both, or nil.
func (m *Model) followWarm() tea.Cmd {
	return tea.Batch(m.followFirst(), m.followRow())
}

// followRow starts the dwell of the row under the cursor when it changed, and cancels the warm
// of the row the cursor left.
//
// Returns:
//   - tea.Cmd: the dwell, which delivers a warmDueMsg, or nil.
func (m *Model) followRow() tea.Cmd {
	warm := &m.view.warm

	target, ok := m.warmRow()
	if target == warm.want {
		return nil
	}

	warm.gen++

	warm.want, warm.since = target, m.view.now()

	if warm.row.target != target {
		warm.row.stop()
	}

	if !ok {
		return nil
	}

	return dwell(warm.gen, warmDwell)
}

// dwell waits before a dwell's end is checked.
//
// Parameters:
//   - gen: the dwell's number.
//   - wait: how long to wait.
//
// Returns:
//   - tea.Cmd: the wait, which delivers a warmDueMsg.
func dwell(gen uint64, wait time.Duration) tea.Cmd {
	return tea.Tick(wait, func(time.Time) tea.Msg { return warmDueMsg{gen: gen} })
}

// followFirst warms the first entry of an open playlist's detail once its entries load, and
// cancels that warm once the detail closes or shows another playlist.
//
// Returns:
//   - tea.Cmd: the warm, which delivers a warmedMsg, or nil.
func (m *Model) followFirst() tea.Cmd {
	warm := &m.view.warm

	detail := m.view.lists.detail
	if detail == nil || m.view.tab != tabPlaylists {
		warm.first.stop()

		warm.opened = warmTarget{key: "", ref: ""}

		return nil
	}

	opened := warmTarget{key: detail.album.Source, ref: detail.album.Ref}
	if opened == warm.opened || !detail.list.Loaded {
		return nil
	}

	warm.first.stop()

	warm.opened = opened

	if len(detail.list.Tracks) == 0 {
		return nil
	}

	return m.startWarm(&warm.first, warmTarget{key: detail.list.Tracks[0].Source, ref: detail.list.Tracks[0].Ref})
}

// landWarm takes in the end of a dwell, which warms its row when the cursor still rests on it
// and has rested there for [warmDwell] by the model's clock, or waits the rest of the time, and
// the end of a warm, which frees its context.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the warm a dwell starts, the rest of its wait, or nil.
//   - bool: whether the message was the warms'.
func (m *Model) landWarm(msg tea.Msg) (tea.Cmd, bool) {
	warm := &m.view.warm

	switch msg := msg.(type) {
	case warmDueMsg:
		if msg.gen != warm.gen || warm.want.ref == "" || warm.row.target == warm.want {
			return nil, true
		}

		if left := warmDwell - m.view.now().Sub(warm.since); left > 0 {
			return dwell(warm.gen, left), true
		}

		return m.startWarm(&warm.row, warm.want), true
	case warmedMsg:
		for _, run := range []*warmRun{&warm.row, &warm.first} {
			if run.target == msg.target {
				run.stop()
			}
		}

		return nil, true
	default:
		return nil, false
	}
}

// startWarm warms an item outside the update loop, as run, unless its source warms nothing or
// knows it cannot play.
//
// Parameters:
//   - run: the slot the warm takes, whose warm in flight it cancels.
//   - target: the item.
//
// Returns:
//   - tea.Cmd: the warm, which delivers a warmedMsg, or nil.
func (m *Model) startWarm(run *warmRun, target warmTarget) tea.Cmd {
	run.stop()

	warmer, ok := m.warmer(target.key)
	if !ok || warmer.Unavailable(target.ref) {
		return nil
	}

	ctx, cancel := context.WithCancel(m.ctx)

	run.cancel, run.target = cancel, target

	return func() tea.Msg {
		return warmedMsg{err: warmer.Warm(ctx, target.ref), target: target}
	}
}

// warmRow returns the item under the cursor of the view that shows, when its source warms its
// items: a row of a playlist's detail, a track of the search, or an entry of the Queue view.
//
// Returns:
//   - warmTarget: the item, or the zero target.
//   - bool: whether there is one to warm.
func (m *Model) warmRow() (warmTarget, bool) {
	none := warmTarget{key: "", ref: ""}
	target := m.cursorItem()

	if target.ref == "" {
		return none, false
	}

	if _, ok := m.warmer(target.key); !ok {
		return none, false
	}

	return target, true
}

// cursorItem returns the item under the cursor of the view that shows: a track of the search,
// a row of the Playlists view's detail, or an entry of the Queue view.
//
// Returns:
//   - warmTarget: the item, or the zero target when the view shows none.
func (m *Model) cursorItem() warmTarget {
	vw := &m.view
	none := warmTarget{key: "", ref: ""}

	switch {
	case vw.dialog != nil, vw.welcome != nil, vw.settings != nil, vw.nowPlaying.Open:
		return none
	case vw.search.Showing():
		if track, ok := vw.search.FocusedTrack(); ok {
			return warmTarget{key: track.Source, ref: track.Ref}
		}

		return none
	case vw.tab == tabPlaylists:
		detail := vw.lists.detail
		if detail == nil || detail.list.Pos.Cursor >= len(detail.list.Tracks) {
			return none
		}

		track := &detail.list.Tracks[detail.list.Pos.Cursor]

		return warmTarget{key: track.Source, ref: track.Ref}
	case vw.tab == tabQueue:
		entries := m.state.Queue
		if at := vw.queue.Position(&m.state); at < len(entries) {
			return warmTarget{key: entries[at].Item.Source, ref: entries[at].Item.Ref}
		}

		return none
	default:
		return none
	}
}

// stop cancels the warm in flight, if any.
func (r *warmRun) stop() {
	if r.cancel != nil {
		r.cancel()
	}

	r.cancel, r.target = nil, warmTarget{key: "", ref: ""}
}
