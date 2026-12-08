// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package warm

import (
	"context"
	"time"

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

// Step is work the warms return, either the wait of a dwell or a warm. It blocks. The caller
// runs it outside its own loop and passes what it returns to [Warms.Land].
type Step func() Landed

// Landed is the end of a dwell or of a warm, which [Warms.Land] takes in. The zero Landed ends
// nothing.
type Landed struct {
	// due is the end of a dwell, or nil.
	due *due
	// warmed is the end of a warm, or nil.
	warmed *warmed
}

// Warms starts and cancels the warms as what the frame shows changes. A cursor that moves on
// cancels the dwell and the warm of the row it left, so a burst of moves warms the last row
// alone. A detail that closes cancels the warm of its first entry. The outcome of a warm only
// redraws the rows, since an item found unavailable then dims.
//
// It holds no lock, so only the caller's loop may use it.
type Warms struct {
	// ctx is the context the warms and the dwells derive from.
	ctx context.Context //nolint:containedctx // The warms derive from the caller's lifetime.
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

// due ends a dwell.
type due struct {
	// gen is the number of the dwell.
	gen uint64
}

// warmed ends a warm.
type warmed struct {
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
//   - ctx: the context the warms and the dwells derive from.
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

// Follow updates the warms to what the frame shows, after every message. It warms the first
// entry of a playlist once its detail has loaded and cancels that warm once the detail closes. It
// starts the dwell of the row under the cursor when it changed, canceling the warm of the row it
// left.
//
// Parameters:
//   - shown: what the frame shows.
//   - now: the time by the caller's clock.
//
// Returns:
//   - []Step: the warm of the first entry, the dwell, both, or none.
func (w *Warms) Follow(shown *Shown, now time.Time) []Step {
	var steps []Step

	if step := w.followFirst(shown); step != nil {
		steps = append(steps, step)
	}

	if step := w.followRow(shown.Row, now); step != nil {
		steps = append(steps, step)
	}

	return steps
}

// Land takes in the end of a dwell or of a warm. The end of a dwell warms its row when the cursor
// still rests on it and has rested there for 400 ms. Otherwise it waits the rest of the time. The
// end of a warm frees its context.
//
// Parameters:
//   - landed: the end of a dwell or of a warm.
//   - now: the time by the caller's clock.
//
// Returns:
//   - []Step: the warm a dwell starts, the rest of its wait, or none.
func (w *Warms) Land(landed Landed, now time.Time) []Step {
	switch {
	case landed.due != nil:
		return w.landDue(landed.due, now)
	case landed.warmed != nil:
		for _, each := range []*run{&w.row, &w.first} {
			if each.target == landed.warmed.target {
				each.stop()
			}
		}

		return nil
	default:
		return nil
	}
}

// followFirst warms the first entry of an open playlist's detail once its entries load, and
// cancels that warm once the detail closes or shows another playlist.
//
// Parameters:
//   - shown: what the frame shows.
//
// Returns:
//   - Step: the warm, or nil.
func (w *Warms) followFirst(shown *Shown) Step {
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
//   - now: the time by the caller's clock.
//
// Returns:
//   - Step: the dwell, or nil.
func (w *Warms) followRow(row Target, now time.Time) Step {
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

	return dwell(w.ctx, w.gen, dwellTime)
}

// landDue takes in the end of a dwell. It warms the row of the dwell when the cursor still rests
// on it and has rested there for 400 ms, and otherwise waits the rest of the time.
//
// Parameters:
//   - ended: the end of the dwell.
//   - now: the time by the caller's clock.
//
// Returns:
//   - []Step: the warm, the rest of the wait, or none.
func (w *Warms) landDue(ended *due, now time.Time) []Step {
	if ended.gen != w.gen || w.want.Ref == "" || w.row.target == w.want {
		return nil
	}

	if left := dwellTime - now.Sub(w.since); left > 0 {
		return []Step{dwell(w.ctx, w.gen, left)}
	}

	if step := w.start(&w.row, w.want); step != nil {
		return []Step{step}
	}

	return nil
}

// start warms an item in a slot, unless its source warms nothing or knows it cannot play.
//
// Parameters:
//   - slot: the slot the warm takes, whose warm in flight it cancels.
//   - target: the item.
//
// Returns:
//   - Step: the warm, or nil.
func (w *Warms) start(slot *run, target Target) Step {
	slot.stop()

	warmer, ok := w.warmers.Warmer(target.Source)
	if !ok || warmer.Unavailable(target.Ref) {
		return nil
	}

	ctx, cancel := context.WithCancel(w.ctx)

	slot.cancel, slot.target = cancel, target

	return func() Landed {
		return Landed{due: nil, warmed: &warmed{err: warmer.Warm(ctx, target.Ref), target: target}}
	}
}

// dwell waits before the end of a dwell is checked. Once the warms' context ends, the wait ends
// at once, and its result ends nothing.
//
// Parameters:
//   - ctx: the warms' context.
//   - gen: the number of the dwell.
//   - wait: how long to wait.
//
// Returns:
//   - Step: the wait, which returns the end of the dwell.
func dwell(ctx context.Context, gen uint64, wait time.Duration) Step {
	return func() Landed {
		timer := time.NewTimer(wait)
		defer timer.Stop()

		select {
		case <-timer.C:
			return Landed{due: &due{gen: gen}, warmed: nil}
		case <-ctx.Done():
			return Landed{due: nil, warmed: nil}
		}
	}
}

// stop cancels the warm in flight, if any.
func (r *run) stop() {
	if r.cancel != nil {
		r.cancel()
	}

	r.cancel, r.target = nil, Target{}
}
