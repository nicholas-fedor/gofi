// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dispatch

import (
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/plays"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// eventKind is what happened to a play.
type eventKind int

// event is one thing that happened to a play, for the dispatcher to report.
type event struct {
	// at is when the play started.
	at time.Time
	// stream is the stream title the play is for, or "" for a track.
	stream string
	// track is the play's track.
	track scrobble.Track
	// position is how far the track played, for a stop.
	position time.Duration
	// entry is the queue entry's ID.
	entry uint64
	// revision is the source's revision when it gave the stream the play started with.
	revision int64
	// kind is what happened.
	kind eventKind
}

// play follows one play of a queue entry, or of one title on a live stream, from snapshot to
// snapshot. It keeps only what counting needs, never a copy of the playback state.
type play struct {
	// started is when the play first played, or the zero time before.
	started time.Time
	// stream is the stream title the play is for, or "" for a track.
	stream string
	// track is the play's track.
	track scrobble.Track
	// entry is the queue entry's ID.
	entry uint64
	// revision is the source's revision when it gave the stream the play started with.
	revision int64
	// played is how long the play has played.
	played time.Duration
	// position is the position at the last snapshot.
	position time.Duration
	// heard reports whether the last snapshot was heard playing, which takes a playing, opened
	// entry. A dropped stream that is redialing is not heard, since its silence is no play.
	heard bool
	// begun reports whether the play is playing or paused since it first played, when its start was
	// reported, or since it played again after a stop.
	begun bool
	// counted reports whether the play counted.
	counted bool
}

// counter turns snapshots into the events of the plays they show.
type counter struct {
	// cur is the play on now, or nil.
	cur *play
	// steps measures each snapshot against the one before.
	steps plays.Observer
}

// Event kinds.
const (
	// eventStarted is a play that started, or played again after a stop.
	eventStarted eventKind = iota + 1
	// eventCounted is a play that counts.
	eventCounted
	// eventStopped is a play that ended or stopped.
	eventStopped
)

// The count rules, from the Last.fm and ListenBrainz guidelines.
const (
	// minPlayed is the least a play must play to count, and the shortest track that counts.
	minPlayed = 30 * time.Second
	// capPlayed is the longest a play has to play before it counts, whatever the length of its
	// track.
	capPlayed = 4 * time.Minute
	// seekTolerance is how far back the position must jump for a new play to begin, so a position
	// that wavers never starts the track over.
	seekTolerance = time.Second
	// share divides a track's length into the part a play must play to count, which is half of it.
	share = 2
	// restartWindow is how close to the start a jump back must land to begin a new play.
	restartWindow = 5 * time.Second
	// titleSeparator splits a stream title into its artist and its title.
	titleSeparator = " - "
)

// observe follows one snapshot and returns what happened to the plays it shows.
//
// Parameters:
//   - st: the snapshot.
//   - now: when the snapshot came.
//
// Returns:
//   - []event: the events, in order.
func (c *counter) observe(st *playback.State, now time.Time) []event {
	var events []event

	step := c.steps.Observe(st, now)
	snap := &step.Now

	if c.cur != nil && !c.cur.shows(snap) {
		events = c.cur.leave(snap)
		c.cur = nil
	}

	if snap.Index < 0 {
		return events
	}

	if c.cur == nil {
		c.cur = newPlay(snap)
		if c.cur == nil {
			return events
		}
	} else if c.cur.restarted(snap) {
		// The track started over.
		events = append(events, c.cur.stop()...)
		c.cur = newPlay(snap)
	} else if c.cur.heard {
		// The time the position moved is played when the snapshot before was heard playing and
		// the move is no seek. The time its entry took to open or redial never counts.
		c.cur.played += step.Moved
	}

	return append(events, c.cur.update(snap, now)...)
}

// newPlay returns a play of the current entry of a snapshot. It returns nil for a live stream whose
// stream title lacks an artist or a title. It returns nil for a podcast episode too, which is no
// music play.
//
// Parameters:
//   - snap: the snapshot, with a current entry.
//
// Returns:
//   - *play: the play, which has not begun.
func newPlay(snap *plays.Snapshot) *play {
	item := &snap.Item
	if item.Source == source.PodcastKey {
		return nil
	}

	track := scrobble.Track{
		Source: item.Source, Ref: item.Ref, Artist: item.Artist, Title: item.Title, Album: item.Album,
		Length: snap.Length, Radio: item.Source == source.RadioKey,
	}

	if track.Radio {
		artist, title, ok := strings.Cut(snap.StreamTitle, titleSeparator)

		track.Artist, track.Title, track.Album = strings.TrimSpace(artist), strings.TrimSpace(title), ""
		if !ok || track.Artist == "" || track.Title == "" {
			return nil
		}
	}

	return &play{
		started: time.Time{}, track: track, stream: snap.StreamTitle, entry: snap.Entry, revision: 0, played: 0,
		position: snap.Position, heard: snap.Audible(), begun: false, counted: false,
	}
}

// event returns an event of the play.
//
// Parameters:
//   - kind: what happened.
//
// Returns:
//   - event: the event.
func (p *play) event(kind eventKind) event {
	return event{
		at: p.started, stream: p.stream, track: p.track, position: p.position, entry: p.entry,
		revision: p.revision, kind: kind,
	}
}

// leave ends the play because a snapshot shows something else. A live stream's title that the
// station replaced was heard to its end, so it counts then once it played long enough.
//
// Parameters:
//   - snap: the snapshot that shows something else.
//
// Returns:
//   - []event: the play's last events.
func (p *play) leave(snap *plays.Snapshot) []event {
	var events []event

	if p.track.Radio && p.begun && !p.counted && snap.Entry == p.entry && p.played >= minPlayed {
		p.counted = true
		events = append(events, p.event(eventCounted))
	}

	return append(events, p.stop()...)
}

// reached reports whether the play has played long enough to count. That is half its track or 4
// minutes, whichever is less, but never less than 30 seconds, or 4 minutes for a track of unknown
// length. A track shorter than 30 seconds never counts.
//
// Returns:
//   - bool: whether the play counts.
func (p *play) reached() bool {
	switch {
	case p.track.Length <= 0:
		return p.played >= capPlayed
	case p.track.Length < minPlayed:
		return false
	default:
		return p.played >= max(minPlayed, min(p.track.Length/share, capPlayed))
	}
}

// restarted reports whether a snapshot shows the play's track starting over, by a jump back to near
// the start after the play counted. A jump back before the play counted is a seek, and the play
// goes on.
//
// Parameters:
//   - snap: the snapshot.
//
// Returns:
//   - bool: whether a new play begins.
func (p *play) restarted(snap *plays.Snapshot) bool {
	return p.counted && snap.Position < restartWindow && snap.Position < p.position-seekTolerance
}

// shows reports whether a snapshot shows this play, with the same entry and, on a live stream, the
// same title.
//
// Parameters:
//   - snap: the snapshot.
//
// Returns:
//   - bool: whether snap shows the play.
func (p *play) shows(snap *plays.Snapshot) bool {
	return snap.Entry == p.entry && (!p.track.Radio || snap.StreamTitle == p.stream)
}

// stop ends the play's stretch of playing, if it began.
//
// Returns:
//   - []event: the stop, or none.
func (p *play) stop() []event {
	if !p.begun {
		return nil
	}

	p.begun = false

	return []event{p.event(eventStopped)}
}

// update records a snapshot of the play and returns what it started, stopped, or counted.
//
// Parameters:
//   - snap: the snapshot, of the current entry.
//   - now: when the snapshot came.
//
// Returns:
//   - []event: the events, in order.
func (p *play) update(snap *plays.Snapshot, now time.Time) []event {
	var events []event

	if !p.track.Radio {
		p.track.Length = snap.Length
	}

	p.position, p.heard = snap.Position, snap.Audible()

	switch {
	case snap.Stopped:
		events = p.stop()
	case snap.Heard && !p.begun:
		p.begun = true

		if p.started.IsZero() {
			p.started, p.revision = now, snap.Revision
		}

		events = append(events, p.event(eventStarted))
	default:
	}

	if p.begun && !p.counted && p.reached() {
		p.counted = true
		events = append(events, p.event(eventCounted))
	}

	return events
}
