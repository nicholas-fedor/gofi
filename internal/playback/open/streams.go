// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package open

import (
	"iter"
	"maps"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// Streams keeps what each live stream the queue plays said about itself: its details as it
// opened, and the latest title it reported. Both are keyed by the stream rather than the entry,
// because a stream opens while the entry before it plays its last frames. Each stream keeps its
// own, so a stream opening does not hide those of the current one. They last while a paused
// stream has no connection. It holds no lock, so only the playback controller's goroutine may
// use it.
type Streams struct {
	// details holds what each live stream said about itself when it opened, by
	// [queue.Item.StreamKey].
	details map[string]audio.Live
	// titles holds the latest title each live stream reported, by [queue.Item.StreamKey].
	titles map[string]string
}

// NewStreams returns streams that know of no stream yet.
//
// Returns:
//   - *Streams: the streams.
func NewStreams() *Streams {
	return &Streams{details: make(map[string]audio.Live), titles: make(map[string]string)}
}

// Of returns what the stream of item said about itself.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - string: the latest title the stream reported, or "".
//   - audio.Live: its details, or the zero Live when it is not a live stream or has not said.
func (s *Streams) Of(item *queue.Item) (string, audio.Live) {
	key := item.StreamKey()

	return s.titles[key], s.details[key]
}

// Record keeps what the stream of item said about itself as it opened. It drops what the
// streams no entry of queued plays said.
//
// Parameters:
//   - item: the item whose stream opened.
//   - live: what the stream said about itself.
//   - queued: the queue.
func (s *Streams) Record(item *queue.Item, live audio.Live, queued *queue.Queue) {
	s.details[item.StreamKey()] = live
	s.drop(queued)
}

// Take records the titles the loaded tracks' live streams set since the last look. A stream that
// opens while the entry before it plays its last frames sets titles before its entry is current,
// and the title on air shows once it is. When a title came, it drops what the streams no entry of
// queued plays said.
//
// Parameters:
//   - tracks: each loaded track with the entry it plays.
//   - queued: the queue.
//
// Returns:
//   - bool: whether a title came.
func (s *Streams) Take(tracks iter.Seq2[*engine.Track, uint64], queued *queue.Queue) bool {
	came := false

	for track, id := range tracks {
		feed := track.Decoded().Live
		if feed == nil {
			continue
		}

		title, fresh := feed.Title()
		entry, ok := queued.Entry(id)

		if fresh && ok {
			s.titles[entry.Item.StreamKey()] = title
			came = true
		}
	}

	if came {
		s.drop(queued)
	}

	return came
}

// drop drops the details and titles of the streams no entry of queued plays.
//
// Parameters:
//   - queued: the queue.
func (s *Streams) drop(queued *queue.Queue) {
	kept := make(map[string]bool, len(queued.Entries))
	for i := range queued.Entries {
		kept[queued.Entries[i].Item.StreamKey()] = true
	}

	maps.DeleteFunc(s.details, func(key string, _ audio.Live) bool { return !kept[key] })
	maps.DeleteFunc(s.titles, func(key, _ string) bool { return !kept[key] })
}
