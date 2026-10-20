// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Status is the playback state as the protocol carries it.
type Status struct {
	// Status is stopped, playing or paused. While the current entry opens, it is what the entry
	// does once it opens.
	Status string `json:"status"`
	// Repeat is off, all or one.
	Repeat string `json:"repeat"`
	// Error is the most recent playback error, or "".
	Error string `json:"error,omitempty"`
	// StreamTitle is what a radio station says is on air, or "".
	StreamTitle string `json:"streamTitle,omitempty"`
	// Queue lists the entries in play order.
	Queue []Entry `json:"queue"`
	// Version increases with every change.
	Version uint64 `json:"version"`
	// Current is the ID of the entry being heard, or 0.
	Current uint64 `json:"current"`
	// PositionMs is the elapsed time of the current entry in milliseconds.
	PositionMs int64 `json:"positionMs"`
	// DurationMs is the length of the current entry in milliseconds, or 0 when unknown.
	DurationMs int64 `json:"durationMs"`
	// Volume is the gain from 0 to 1.
	Volume float64 `json:"volume"`
	// Shuffle reports whether play order is shuffled.
	Shuffle bool `json:"shuffle"`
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

// ErrUnknownRepeat is returned for a repeat mode other than off, all or one.
var ErrUnknownRepeat = errors.New("unknown repeat mode")

// statusOf converts a playback snapshot to its wire form.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - Status: the wire form.
func statusOf(st *playback.State) Status {
	return statusWith(st, queueOf(st.Queue))
}

// statusWith converts a playback snapshot to its wire form with a queue already converted.
//
// Parameters:
//   - st: the snapshot.
//   - queue: the wire form of the snapshot's queue, as queueOf returns it.
//
// Returns:
//   - Status: the wire form.
func statusWith(st *playback.State, queue []Entry) Status {
	message := ""
	if st.Err != nil {
		message = st.Err.Error()
	}

	return Status{
		Status:      st.Status.String(),
		Repeat:      st.Repeat.String(),
		Error:       message,
		StreamTitle: st.StreamTitle,
		Queue:       queue,
		Version:     st.Version,
		Current:     st.Current,
		PositionMs:  st.Position.Milliseconds(),
		DurationMs:  st.Duration.Milliseconds(),
		Volume:      st.Volume,
		Shuffle:     st.Shuffle,
		Loading:     st.Loading,
	}
}

// queueOf converts queue entries to their wire form.
//
// Parameters:
//   - entries: the entries, in play order.
//
// Returns:
//   - []Entry: the wire form.
func queueOf(entries []playback.Entry) []Entry {
	queue := make([]Entry, 0, len(entries))
	for i := range entries {
		entry := &entries[i]

		queue = append(queue, Entry{
			Source:     entry.Item.Source,
			Title:      entry.Item.Title,
			Artist:     entry.Item.Artist,
			Album:      entry.Item.Album,
			ID:         entry.ID,
			DurationMs: entry.Item.Duration.Milliseconds(),
			Year:       entry.Item.Year,
		})
	}

	return queue
}

// ParseRepeat returns the repeat mode a name stands for.
//
// Parameters:
//   - name: off, all or one.
//
// Returns:
//   - playback.Repeat: the mode.
//   - error: [ErrUnknownRepeat] for any other name.
func ParseRepeat(name string) (playback.Repeat, error) {
	for _, mode := range []playback.Repeat{playback.RepeatOff, playback.RepeatAll, playback.RepeatOne} {
		if mode.String() == name {
			return mode, nil
		}
	}

	return playback.RepeatOff, fmt.Errorf("%w: %q", ErrUnknownRepeat, name)
}
