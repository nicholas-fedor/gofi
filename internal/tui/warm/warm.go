// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package warm

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// Target is an item to warm.
type Target struct {
	// Source is the item's source.
	Source string
	// Ref is the item.
	Ref string
}

// Shown is what the frame shows that the warms follow.
type Shown struct {
	// Row is the item under the cursor of the view that shows, or the zero target.
	Row Target
	// Opened is the playlist whose detail shows, as its source and Ref, or the zero target.
	Opened Target
	// First is the first entry of that detail, or the zero target while it lists none.
	First Target
	// Loaded reports whether the detail's entries have loaded.
	Loaded bool
}

// Warmers finds the sources that warm their items.
type Warmers interface {
	// Warmer returns the source with a key when it warms its items.
	Warmer(key string) (source.Warmer, bool)
}

// Warms keeps the warms in step with what the frame shows. A cursor that moves on cancels the
// dwell and the warm of the row it left, so a burst of moves warms the last row alone. A detail
// that closes cancels the warm of its first entry. A warm's outcome only redraws the rows, since
// an item found unavailable then dims.
//
// It holds no lock, so only the update loop may use it.
type Warms struct {
	// ctx is the context the warms derive from.
	ctx context.Context //nolint:containedctx // The warms derive from the TUI's lifetime.
	// warmers finds the sources that warm their items.
	warmers Warmers
	// since is when the row under the cursor came to rest there.
	since time.Time
	// row is the warm of the row under the cursor.
	row run
	// first is the warm of an open playlist's first entry.
	first run
	// want is the row the dwell waits on, or the zero target for none.
	want Target
	// opened is the playlist whose first entry was warmed.
	opened Target
	// gen numbers the dwells, so the end of one the cursor left is dropped.
	gen uint64
}

// run is one warm in flight.
type run struct {
	// cancel ends it, or is nil while none runs.
	cancel context.CancelFunc
	// target is what it warms.
	target Target
}

// dueMsg ends a dwell.
type dueMsg struct {
	// gen is the dwell's number.
	gen uint64
}

// warmedMsg ends a warm.
type warmedMsg struct {
	// err is why the warm failed, or nil. It changes nothing but what the source knows of the
	// item, which the rows show, so it is dropped.
	err error
	// target is what it warmed.
	target Target
}

// dwellTime is how long a row rests under the cursor before it warms.
const dwellTime = 400 * time.Millisecond

// New returns warms that have warmed nothing.
//
// Parameters:
//   - ctx: the context the warms derive from.
//   - warmers: finds the sources that warm their items.
//
// Returns:
//   - *Warms: the warms.
func New(ctx context.Context, warmers Warmers) *Warms {
	return &Warms{
		ctx: ctx, warmers: warmers, since: time.Time{}, row: run{cancel: nil, target: Target{}},
		first: run{cancel: nil, target: Target{}}, want: Target{}, opened: Target{}, gen: 0,
	}
}

// Follow keeps the warms in step with what the frame shows, after every message. It warms the
// first entry of a playlist whose detail just loaded and cancels that warm once the detail closes.
// It starts the dwell of the row under the cursor when it changed, canceling the warm of the row
// it left.
//
// Parameters:
//   - shown: what the frame shows.
//   - now: the time by the TUI's clock.
//
// Returns:
//   - tea.Cmd: the warm of the first entry, the dwell, both, or nil.
func (w *Warms) Follow(shown *Shown, now time.Time) tea.Cmd {
	return tea.Batch(w.followFirst(shown), w.followRow(shown.Row, now))
}

// Land takes in the end of a dwell and the end of a warm. The end of a dwell warms its row when
// the cursor still rests on it and has rested there for 400 ms. Otherwise it waits the rest of
// the time. The end of a warm frees its context.
//
// Parameters:
//   - msg: the message.
//   - now: the time by the TUI's clock.
//
// Returns:
//   - tea.Cmd: the warm a dwell starts, the rest of its wait, or nil.
//   - bool: whether the message was the warms'.
func (w *Warms) Land(msg tea.Msg, now time.Time) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case dueMsg:
		if msg.gen != w.gen || w.want.Ref == "" || w.row.target == w.want {
			return nil, true
		}

		if left := dwellTime - now.Sub(w.since); left > 0 {
			return dwell(w.gen, left), true
		}

		return w.start(&w.row, w.want), true
	case warmedMsg:
		for _, each := range []*run{&w.row, &w.first} {
			if each.target == msg.target {
				each.stop()
			}
		}

		return nil, true
	default:
		return nil, false
	}
}

// followFirst warms the first entry of an open playlist's detail once its entries load, and
// cancels that warm once the detail closes or shows another playlist.
//
// Parameters:
//   - shown: what the frame shows.
//
// Returns:
//   - tea.Cmd: the warm, which delivers a warmedMsg, or nil.
func (w *Warms) followFirst(shown *Shown) tea.Cmd {
	if shown.Opened == (Target{}) {
		w.first.stop()

		w.opened = Target{}

		return nil
	}

	if shown.Opened == w.opened || !shown.Loaded {
		return nil
	}

	w.first.stop()

	w.opened = shown.Opened

	if shown.First.Ref == "" {
		return nil
	}

	return w.start(&w.first, shown.First)
}

// followRow starts the dwell of the row under the cursor when it changed, and cancels the warm of
// the row the cursor left. A row whose source warms nothing has no dwell.
//
// Parameters:
//   - row: the item under the cursor, or the zero target.
//   - now: the time by the TUI's clock.
//
// Returns:
//   - tea.Cmd: the dwell, which delivers a dueMsg, or nil.
func (w *Warms) followRow(row Target, now time.Time) tea.Cmd {
	if _, ok := w.warmers.Warmer(row.Source); row.Ref == "" || !ok {
		row = Target{}
	}

	if row == w.want {
		return nil
	}

	w.gen++

	w.want, w.since = row, now

	if w.row.target != row {
		w.row.stop()
	}

	if row.Ref == "" {
		return nil
	}

	return dwell(w.gen, dwellTime)
}

// start warms an item outside the update loop, in a slot, unless its source warms nothing or
// knows it cannot play.
//
// Parameters:
//   - slot: the slot the warm takes, whose warm in flight it cancels.
//   - target: the item.
//
// Returns:
//   - tea.Cmd: the warm, which delivers a warmedMsg, or nil.
func (w *Warms) start(slot *run, target Target) tea.Cmd {
	slot.stop()

	warmer, ok := w.warmers.Warmer(target.Source)
	if !ok || warmer.Unavailable(target.Ref) {
		return nil
	}

	ctx, cancel := context.WithCancel(w.ctx)

	slot.cancel, slot.target = cancel, target

	return func() tea.Msg {
		return warmedMsg{err: warmer.Warm(ctx, target.Ref), target: target}
	}
}

// dwell waits before a dwell's end is checked.
//
// Parameters:
//   - gen: the dwell's number.
//   - wait: how long to wait.
//
// Returns:
//   - tea.Cmd: the wait, which delivers a dueMsg.
func dwell(gen uint64, wait time.Duration) tea.Cmd {
	return tea.Tick(wait, func(time.Time) tea.Msg { return dueMsg{gen: gen} })
}

// stop cancels the warm in flight, if any.
func (r *run) stop() {
	if r.cancel != nil {
		r.cancel()
	}

	r.cancel, r.target = nil, Target{}
}
