// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"errors"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
)

// Status is the playback state as the protocol carries it.
type Status struct {
	// Entry is the entry being heard, or nil when none is. queue.list lists the rest.
	Entry *Entry `json:"entry,omitempty"`
	// Sleep is the sleep timer, or nil while it is off.
	Sleep *Sleep `json:"sleep,omitempty"`
	// Status is stopped, playing or paused. While the current entry opens, it is what the entry
	// does once it opens.
	Status string `json:"status"`
	// Repeat is off, all or one.
	Repeat string `json:"repeat"`
	// Error is the most recent playback error, or "".
	Error string `json:"error,omitempty"`
	// StreamTitle is what a radio station says is on air, or "".
	StreamTitle string `json:"streamTitle,omitempty"`
	// StreamArt is the link to the art a radio station names with what is on air, or "".
	StreamArt string `json:"streamArt,omitempty"`
	// Version increases with every change.
	Version uint64 `json:"version"`
	// QueueVersion changes whenever the queue's entries or play order do.
	QueueVersion uint64 `json:"queueVersion"`
	// Current is the ID of the entry being heard, or 0.
	Current uint64 `json:"current"`
	// PositionMs is the elapsed time of the current entry in milliseconds.
	PositionMs int64 `json:"positionMs"`
	// DurationMs is the length of the current entry in milliseconds, or 0 when unknown.
	DurationMs int64 `json:"durationMs"`
	// QueueLength is how many entries the queue holds.
	QueueLength int `json:"queueLength"`
	// Volume is the gain from 0 to 1, or while Muted, the level the output returns to.
	Volume float64 `json:"volume"`
	// Shuffle reports whether play order is shuffled.
	Shuffle bool `json:"shuffle"`
	// Muted reports whether the output is silent while Volume keeps its level.
	Muted bool `json:"muted,omitempty"`
	// Loading reports whether the current entry is opening, so nothing of it plays yet.
	Loading bool `json:"loading,omitempty"`
}

// Entry is one queue entry. It carries display metadata only, never the reference a source
// opens, so nothing that could hold credentials crosses the socket.
type Entry struct {
	// Source names the source the entry comes from.
	Source string `json:"source"`
	// Title is the display name.
	Title string `json:"title"`
	// Artist is the track artist, or "".
	Artist string `json:"artist"`
	// Album is the album name, or "".
	Album string `json:"album"`
	// ID identifies the entry in the queue.
	ID uint64 `json:"id"`
	// DurationMs is the length in milliseconds, or 0 when unknown.
	DurationMs int64 `json:"durationMs"`
	// Year is the release year, or 0.
	Year int `json:"year"`
}

// Sleep is the sleep timer on the wire: when it runs out, or that it waits for the end of the
// track. The zero Sleep is off.
type Sleep struct {
	// AtMs is when the timer runs out, in milliseconds since the Unix epoch, or 0.
	AtMs int64 `json:"atMs,omitempty"`
	// TrackEnd reports whether playback stops at the end of the track that plays.
	TrackEnd bool `json:"trackEnd,omitempty"`
}

// QueuePage is part of the queue, as queue.list returns it, or the whole queue, as
// [Remote.Queue] returns it.
type QueuePage struct {
	// Entries are the entries, in play order.
	Entries []Entry `json:"entries"`
	// Version is the version of the queue the entries come from.
	Version uint64 `json:"version"`
	// Current is the ID of the entry being heard, or 0.
	Current uint64 `json:"current"`
	// Total is how many entries the whole queue holds.
	Total int `json:"total"`
}

// errUnknownRepeat is returned for a repeat mode other than off, all or one.
var errUnknownRepeat = errors.New("unknown repeat mode")

// statusOf converts a playback snapshot to its wire form, which carries the current entry of
// the queue alone.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - Status: the wire form.
func statusOf(st *playback.State) Status {
	message := ""
	if st.Err != nil {
		message = st.Err.Error()
	}

	var current *Entry

	var slept *Sleep

	if st.Sleep.On() {
		slept = new(sleepOf(st.Sleep))
	}

	if i := st.Index(); i >= 0 {
		current = new(entryOf(&st.Queue[i]))
	}

	return Status{
		Status:       st.Status.String(),
		Repeat:       st.Repeat.String(),
		Error:        message,
		StreamTitle:  st.StreamTitle,
		StreamArt:    st.StreamArt,
		Entry:        current,
		Version:      st.Version,
		QueueVersion: st.QueueVersion,
		Current:      st.Current,
		PositionMs:   st.Position.Milliseconds(),
		DurationMs:   st.Duration.Milliseconds(),
		QueueLength:  len(st.Queue),
		Volume:       st.Volume,
		Shuffle:      st.Shuffle,
		Muted:        st.Muted,
		Loading:      st.Loading,
		Sleep:        slept,
	}
}

// Timer returns the sleep timer the wire form carries.
//
// Returns:
//   - sleep.Timer: the timer, the zero timer for the zero Sleep.
func (s Sleep) Timer() sleep.Timer {
	timer := sleep.Timer{At: time.Time{}, TrackEnd: s.TrackEnd}
	if s.AtMs != 0 {
		timer.At = time.UnixMilli(s.AtMs)
	}

	return timer
}

// sleepOf converts a sleep timer to its wire form.
//
// Parameters:
//   - timer: the timer.
//
// Returns:
//   - Sleep: the wire form.
func sleepOf(timer sleep.Timer) Sleep {
	var at int64

	if !timer.At.IsZero() {
		at = timer.At.UnixMilli()
	}

	return Sleep{AtMs: at, TrackEnd: timer.TrackEnd}
}

// queueOf converts queue entries to their wire form.
//
// Parameters:
//   - entries: the entries, in play order.
//
// Returns:
//   - []Entry: the wire form.
func queueOf(entries []queue.Entry) []Entry {
	queued := make([]Entry, 0, len(entries))
	for i := range entries {
		queued = append(queued, entryOf(&entries[i]))
	}

	return queued
}

// entryOf converts a queue entry to its wire form.
//
// Parameters:
//   - entry: the entry.
//
// Returns:
//   - Entry: the wire form.
func entryOf(entry *queue.Entry) Entry {
	return Entry{
		Source:     entry.Item.Source,
		Title:      entry.Item.Title,
		Artist:     entry.Item.Artist,
		Album:      entry.Item.Album,
		ID:         entry.ID,
		DurationMs: entry.Item.Duration.Milliseconds(),
		Year:       entry.Item.Year,
	}
}

// ParseRepeat returns the repeat mode a name stands for.
//
// Parameters:
//   - name: off, all or one.
//
// Returns:
//   - queue.Repeat: the mode.
//   - error: a failure naming the unknown mode for any other name.
func ParseRepeat(name string) (queue.Repeat, error) {
	for _, mode := range []queue.Repeat{queue.RepeatOff, queue.RepeatAll, queue.RepeatOne} {
		if mode.String() == name {
			return mode, nil
		}
	}

	return queue.RepeatOff, fmt.Errorf("%w: %q", errUnknownRepeat, name)
}
