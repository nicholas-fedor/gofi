// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/podcasts"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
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
	track Track
	// position is how far the track played, for a stop.
	position time.Duration
	// entry is the queue entry's ID.
	entry uint64
	// kind is what happened.
	kind eventKind
}

// play follows one play of a queue entry, or of one title on a live stream, from snapshot to
// snapshot. It keeps only what counting needs, never a copy of the playback state.
type play struct {
	// started is when the play first played, or the zero time before.
	started time.Time
	// seen is when the last snapshot came.
	seen time.Time
	// stream is the stream title the play is for, or "" for a track.
	stream string
	// track is the play's track.
	track Track
	// entry is the queue entry's ID.
	entry uint64
	// played is how long the play has played.
	played time.Duration
	// position is the position at the last snapshot.
	position time.Duration
	// heard reports whether the last snapshot was heard playing: playing, and not still opening.
	heard bool
	// begun reports whether the play is playing or paused, since it first played or since it
	// played again after a stop, so its start was reported.
	begun bool
	// counted reports whether the play counted.
	counted bool
}

// counter turns snapshots into the events of the plays they show.
type counter struct {
	// cur is the play on now, or nil.
	cur *play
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
	// capPlayed is how long a play plays before it counts, however long its track.
	capPlayed = 4 * time.Minute
	// seekTolerance is how far the position may move beyond the time between two snapshots
	// before the move counts as a seek, as the media controls tell seeks.
	seekTolerance = time.Second
	// share is the part of a track a play must play to count: one over share, half of it.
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

	if c.cur != nil && !c.cur.shows(st) {
		events = c.cur.leave(st)
		c.cur = nil
	}

	idx := st.Index()
	if idx < 0 {
		return events
	}

	if c.cur == nil {
		c.cur = newPlay(st, idx, now)
		if c.cur == nil {
			return events
		}
	} else if c.cur.restarted(st) {
		// The track started over, as repeat one and going back to the start do.
		events = append(events, c.cur.stop()...)
		c.cur = newPlay(st, idx, now)
	} else {
		c.cur.advance(st, now)
	}

	return append(events, c.cur.update(st, idx, now)...)
}

// newPlay returns a play of the current entry of st, or nil for a live stream whose title does
// not name an artist and a title, and for a podcast episode, which is no music play.
//
// Parameters:
//   - st: the snapshot.
//   - idx: the queue position of the current entry.
//   - now: when the snapshot came.
//
// Returns:
//   - *play: the play, which has not begun.
func newPlay(st *playback.State, idx int, now time.Time) *play {
	item := &st.Queue[idx].Item
	if item.Source == podcasts.SourceName {
		return nil
	}

	track := Track{
		Source: item.Source, Ref: item.Ref, Artist: item.Artist, Title: item.Title, Album: item.Album,
		Length: lengthOf(st, item), Radio: item.Source == radio.Name,
	}

	if track.Radio {
		artist, title, ok := strings.Cut(st.StreamTitle, titleSeparator)

		track.Artist, track.Title, track.Album = strings.TrimSpace(artist), strings.TrimSpace(title), ""
		if !ok || track.Artist == "" || track.Title == "" {
			return nil
		}
	}

	return &play{
		started: time.Time{}, seen: now, track: track, stream: st.StreamTitle, entry: st.Current, played: 0,
		position: st.Position, heard: st.Heard(), begun: false, counted: false,
	}
}

// advance adds the time the play played since the last snapshot: the position's move, when
// the play was heard playing then and the move is no seek. The time its entry took to open
// never counts.
//
// Parameters:
//   - st: the snapshot.
//   - now: when the snapshot came.
func (p *play) advance(st *playback.State, now time.Time) {
	moved := st.Position - p.position
	if p.heard && moved > 0 && moved-now.Sub(p.seen) <= seekTolerance {
		p.played += moved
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
		at: p.started, stream: p.stream, track: p.track, position: p.position, entry: p.entry, kind: kind,
	}
}

// leave ends the play because a snapshot shows something else. A live stream's title that the
// station replaced was heard to its end, so it counts then once it played long enough.
//
// Parameters:
//   - st: the snapshot that shows something else.
//
// Returns:
//   - []event: the play's last events.
func (p *play) leave(st *playback.State) []event {
	var events []event

	if p.track.Radio && p.begun && !p.counted && st.Current == p.entry && p.played >= minPlayed {
		p.counted = true
		events = append(events, p.event(eventCounted))
	}

	return append(events, p.stop()...)
}

// reached reports whether the play has played long enough to count: the least of half its
// track and the cap, and at least the minimum, or the cap for a track of unknown length. A
// track shorter than the minimum never counts.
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

// restarted reports whether a snapshot shows the play's track starting over: a jump back to
// near the start after the play counted. A jump back before the play counted is a seek, and
// the play goes on.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - bool: whether a new play begins.
func (p *play) restarted(st *playback.State) bool {
	return p.counted && st.Position < restartWindow && st.Position < p.position-seekTolerance
}

// shows reports whether a snapshot shows this play: the same entry, and on a live stream the
// same title.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - bool: whether st shows the play.
func (p *play) shows(st *playback.State) bool {
	return st.Current == p.entry && (!p.track.Radio || st.StreamTitle == p.stream)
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

// update records a snapshot of the play and returns what it started, stopped or counted.
//
// Parameters:
//   - st: the snapshot.
//   - idx: the queue position of the current entry.
//   - now: when the snapshot came.
//
// Returns:
//   - []event: the events, in order.
func (p *play) update(st *playback.State, idx int, now time.Time) []event {
	var events []event

	if !p.track.Radio {
		p.track.Length = lengthOf(st, &st.Queue[idx].Item)
	}

	p.position, p.heard, p.seen = st.Position, st.Heard(), now

	switch {
	case st.Status == playback.StatusStopped:
		events = p.stop()
	case st.Heard() && !p.begun:
		p.begun = true

		if p.started.IsZero() {
			p.started = now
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

// lengthOf returns the length of the current entry: the decoder's, or the item's when the
// decoder does not know it yet.
//
// Parameters:
//   - st: the snapshot.
//   - item: the current entry's item.
//
// Returns:
//   - [time.Duration]: the length, or 0 when unknown.
func lengthOf(st *playback.State, item *playback.Item) time.Duration {
	if st.Duration > 0 {
		return st.Duration
	}

	return item.Duration
}
