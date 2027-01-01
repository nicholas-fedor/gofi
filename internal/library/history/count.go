// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/plays"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// play follows one start of a queue entry from snapshot to snapshot. It keeps only what the rule
// needs, never a copy of the playback state.
type play struct {
	// started is when the entry was first heard, or the zero time before.
	started time.Time
	// stream is the stream title at the last snapshot.
	stream string
	// item is the entry's item.
	item queue.Item
	// entry is the queue entry's ID.
	entry uint64
	// revision is the source's revision when it gave the stream that was heard first.
	revision int64
	// position is the position at the last snapshot.
	position time.Duration
	// length is the entry's length, or 0 when unknown.
	length time.Duration
	// heard is how long the entry has been heard.
	heard time.Duration
	// hearing reports whether the last snapshot was heard. It was then playing, opened, and not
	// redialing.
	hearing bool
	// counted reports whether the play counted.
	counted bool
}

// counter turns snapshots into the plays that count by the play rule:
//
//   - A play is one start of a queue entry. The entry becomes current, plays again after a stop, or
//     starts over from its last seconds. Any other seek within the entry, back to its start
//     included, is no new start.
//   - Only time heard counts, which is how far the position moved between two snapshots while the
//     first was heard. A heard snapshot played, had opened, and was not redialing a dropped stream.
//     The time an entry spends loading does not count. A move further than the time between the
//     snapshots is a seek, which adds nothing.
//   - A play counts once it was heard for 30 seconds. An entry shorter than that counts once it was
//     heard to its end, within a second. An entry of unknown length, such as a station, needs 30
//     seconds.
//   - A play counts once per start, whatever is sought in it.
//   - When the entry stops or another takes its place while it was heard, the time since the last
//     snapshot was heard too. That time runs up to the entry's end, so the last tick of a short
//     track still counts it.
//   - Stations and podcast episodes count like tracks. A station's play keeps the stream title
//     on air when it counted.
type counter struct {
	// cur is the play followed, or nil.
	cur *play
	// steps measures each snapshot against the one before.
	steps plays.Observer
}

// The play rule's limits.
const (
	// countAfter is how long a play is heard before it counts.
	countAfter = 30 * time.Second
	// endMargin is how near its end a short entry counts.
	endMargin = time.Second
	// restartWindow is how near its end and its start the position must be on either side of a
	// jump back for the entry to start over.
	restartWindow = 5 * time.Second
	// restartShare caps the restart window of a short entry at one over this share of its length,
	// which is half of it.
	restartShare = 2
)

// follow starts a play of the current entry when none is followed, or adds the time the position
// moved to the play followed when the snapshot before was heard and the move is no seek.
//
// Parameters:
//   - step: the step of an active snapshot.
func (c *counter) follow(step *plays.Step) {
	if c.cur != nil {
		if c.cur.hearing {
			c.cur.heard += step.Moved
		}

		return
	}

	snap := &step.Now

	c.cur = &play{
		started: time.Time{}, stream: snap.StreamTitle, item: snap.Item, entry: snap.Entry, revision: 0,
		position: snap.Position, length: 0, heard: 0, hearing: false, counted: false,
	}
}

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

	step := c.steps.Observe(st, now)
	snap := &step.Now
	active := snap.Index >= 0 && !snap.Stopped

	if c.cur != nil && (!active || snap.Entry != c.cur.entry || c.cur.restarted(snap)) {
		heard, ok := c.cur.leave(step.Since)
		if ok {
			counted = append(counted, heard)
		}

		c.cur = nil
	}

	if !active {
		return counted
	}

	c.follow(&step)

	heard, ok := c.cur.update(snap, now)
	if ok {
		counted = append(counted, heard)
	}

	return counted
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

	return Heard{
		Started: p.started, StreamTitle: p.stream, Item: p.item, Revision: p.revision, Heard: p.heard,
	}, true
}

// leave ends the play. When the entry was heard at the last snapshot, the time since that snapshot
// was heard too, up to the entry's end.
//
// Parameters:
//   - since: the time since the last snapshot.
//
// Returns:
//   - Heard: the play, when it counted only now.
//   - bool: whether it counted only now.
func (p *play) leave(since time.Duration) (Heard, bool) {
	if p.counted || !p.hearing {
		return Heard{}, false
	}

	if p.length > 0 {
		since = min(since, p.length-p.position)
	}

	p.heard += max(since, 0)

	return p.count()
}

// restarted reports whether a snapshot shows the entry starting over, with a jump back from its
// last seconds to its first. For an entry under ten seconds, the window is half its length.
//
// Parameters:
//   - snap: the snapshot.
//
// Returns:
//   - bool: whether a new play begins.
func (p *play) restarted(snap *plays.Snapshot) bool {
	window := min(restartWindow, p.length/restartShare)

	return p.length > 0 && snap.Entry == p.entry && p.position >= p.length-window && snap.Position < window &&
		snap.Position < p.position
}

// update takes in a snapshot of the play and returns it when it counted only now.
//
// Parameters:
//   - snap: the snapshot, of the current entry.
//   - now: when the snapshot came.
//
// Returns:
//   - Heard: the play, when it counted only now.
//   - bool: whether it counted only now.
func (p *play) update(snap *plays.Snapshot, now time.Time) (Heard, bool) {
	p.item, p.length = snap.Item, snap.Length
	p.position, p.stream = snap.Position, snap.StreamTitle
	p.hearing = snap.Audible()

	if p.hearing && p.started.IsZero() {
		p.started, p.revision = now, snap.Revision
	}

	return p.count()
}
