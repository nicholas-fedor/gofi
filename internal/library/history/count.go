// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// play follows one start of a queue entry from snapshot to snapshot. It keeps only what the rule
// needs, never a copy of the playback state.
type play struct {
	// started is when the entry was first heard, or the zero time before.
	started time.Time
	// seen is when the last snapshot came.
	seen time.Time
	// stream is the stream title at the last snapshot.
	stream string
	// item is the entry's item.
	item playback.Item
	// entry is the queue entry's ID.
	entry uint64
	// position is the position at the last snapshot.
	position time.Duration
	// length is the entry's length, or 0 when unknown.
	length time.Duration
	// heard is how long the entry has been heard.
	heard time.Duration
	// hearing reports whether the last snapshot was heard: playing, opened and not redialing.
	hearing bool
	// counted reports whether the play counted.
	counted bool
}

// counter turns snapshots into the plays that count. It applies the play rule:
//
//   - A play is one start of a queue entry: the entry becoming current, playing again after a
//     stop, or starting over from its last seconds, as repeat one does. Any other seek within the
//     entry, back to its start included, is no new start.
//   - Only time heard counts: the moves of the position between two snapshots while the first
//     was heard, so it played, had opened and was not redialing a dropped stream. Nothing counts
//     while the entry is loading, and a move further than the time between the snapshots is a
//     seek, which adds nothing.
//   - A play counts once it was heard for 30 seconds, or, for an entry shorter than that, to its
//     end, within a second. An entry of unknown length, such as a station, needs 30 seconds.
//   - A play counts once per start, so a seek never counts it again.
//   - When the entry stops or another takes its place while it was heard, the time since the
//     last snapshot was heard too, up to the entry's end, so the last tick of a short track
//     still counts it.
//   - Stations and podcast episodes count like tracks. A station's play keeps the stream title
//     on air when it counted.
type counter struct {
	// cur is the play followed, or nil.
	cur *play
}

// The play rule's limits.
const (
	// countAfter is how long a play is heard before it counts.
	countAfter = 30 * time.Second
	// endMargin is how near its end a short entry counts, as the snapshots come a tick apart.
	endMargin = time.Second
	// seekTolerance is how far the position may move beyond the time between two snapshots
	// before the move is a seek.
	seekTolerance = time.Second
	// restartWindow is how near its end and its start the position must be on either side of a
	// jump back for the entry to start over.
	restartWindow = 5 * time.Second
	// restartShare caps the restart window of a short entry at one over this share of its
	// length, half of it.
	restartShare = 2
)

// observe follows one snapshot and returns the plays that counted with it.
//
// Parameters:
//   - st: the snapshot.
//   - now: when the snapshot came.
//
// Returns:
//   - []Heard: the plays that counted, in order.
func (c *counter) observe(st *playback.State, now time.Time) []Heard {
	var counted []Heard

	idx := st.Index()
	active := idx >= 0 && st.Status != playback.StatusStopped

	if c.cur != nil && (!active || st.Current != c.cur.entry || c.cur.restarted(st)) {
		heard, ok := c.cur.leave(now)
		if ok {
			counted = append(counted, heard)
		}

		c.cur = nil
	}

	if !active {
		return counted
	}

	if c.cur == nil {
		c.cur = &play{
			started: time.Time{}, seen: now, stream: st.StreamTitle, item: st.Queue[idx].Item, entry: st.Current,
			position: st.Position, length: 0, heard: 0, hearing: false, counted: false,
		}
	} else {
		c.cur.advance(st, now)
	}

	heard, ok := c.cur.update(st, idx, now)
	if ok {
		counted = append(counted, heard)
	}

	return counted
}

// advance adds the time heard since the last snapshot: the position's move, when the last
// snapshot was heard and the move is no seek.
//
// Parameters:
//   - st: the snapshot.
//   - now: when the snapshot came.
func (p *play) advance(st *playback.State, now time.Time) {
	moved := st.Position - p.position
	if p.hearing && moved > 0 && moved <= now.Sub(p.seen)+seekTolerance {
		p.heard += moved
	}
}

// count counts the play once it was heard long enough, once.
//
// Returns:
//   - Heard: the play, when it counted only now.
//   - bool: whether it counted only now.
func (p *play) count() (Heard, bool) {
	need := countAfter
	if p.length > 0 && p.length < countAfter {
		need = p.length - endMargin
	}

	if p.counted || p.heard <= 0 || p.heard < need {
		return Heard{}, false
	}

	p.counted = true

	return Heard{Started: p.started, StreamTitle: p.stream, Item: p.item, Heard: p.heard}, true
}

// leave ends the play: the time since the last snapshot was heard, up to the entry's end, when
// the entry was heard then.
//
// Parameters:
//   - now: when the snapshot that ends the play came.
//
// Returns:
//   - Heard: the play, when it counted only now.
//   - bool: whether it counted only now.
func (p *play) leave(now time.Time) (Heard, bool) {
	if p.counted || !p.hearing {
		return Heard{}, false
	}

	since := now.Sub(p.seen)
	if p.length > 0 {
		since = min(since, p.length-p.position)
	}

	p.heard += max(since, 0)

	return p.count()
}

// restarted reports whether a snapshot shows the entry starting over: a jump back from its last
// seconds to its first, as repeat one plays it again. For an entry under ten seconds, the window
// is half its length.
//
// Parameters:
//   - st: the snapshot, of the same entry.
//
// Returns:
//   - bool: whether a new play begins.
func (p *play) restarted(st *playback.State) bool {
	window := min(restartWindow, p.length/restartShare)

	return p.length > 0 && st.Current == p.entry && p.position >= p.length-window && st.Position < window &&
		st.Position < p.position
}

// update takes in a snapshot of the play and returns it when it counted only now.
//
// Parameters:
//   - st: the snapshot.
//   - idx: the queue position of the current entry.
//   - now: when the snapshot came.
//
// Returns:
//   - Heard: the play, when it counted only now.
//   - bool: whether it counted only now.
func (p *play) update(st *playback.State, idx int, now time.Time) (Heard, bool) {
	p.item = st.Queue[idx].Item
	p.length = st.Duration

	if p.length <= 0 {
		p.length = p.item.Duration
	}

	p.position, p.seen, p.stream = st.Position, now, st.StreamTitle
	p.hearing = st.Heard() && !st.Reconnecting

	if p.hearing && p.started.IsZero() {
		p.started = now
	}

	return p.count()
}
