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

// Streams keeps what each live stream the queue plays said about itself, which is its details as it
// opened and the latest it reported on air.
//
// Both are keyed by the stream rather than the entry, because a stream opens while the entry before
// it plays its last frames. Each stream keeps its own, so a stream opening does not hide those of
// the current one.
//
// They last while a paused stream has no connection. It holds no lock, so only the playback
// controller's goroutine may use it.
type Streams struct {
	// details holds what each live stream said about itself when it opened, by
	// [queue.Item.StreamKey].
	details map[string]audio.Live
	// onAir holds the latest each live stream reported on air, by [queue.Item.StreamKey].
	onAir map[string]audio.OnAir
}

// NewStreams returns streams that know of no stream yet.
//
// Returns:
//   - *Streams: the streams.
func NewStreams() *Streams {
	return &Streams{details: make(map[string]audio.Live), onAir: make(map[string]audio.OnAir)}
}

// Of returns what the stream of item said about itself.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - audio.OnAir: the latest the stream reported on air, or the zero OnAir.
//   - audio.Live: its details, or the zero Live when it is not a live stream or has not said.
func (s *Streams) Of(item *queue.Item) (audio.OnAir, audio.Live) {
	key := item.StreamKey()

	return s.onAir[key], s.details[key]
}

// Record keeps what the stream of an item said about itself as it opened. It drops what was
// kept for the streams whose entries are not in the queue.
//
// Parameters:
//   - item: the item whose stream opened.
//   - live: what the stream said about itself.
//   - queued: the queue.
func (s *Streams) Record(item *queue.Item, live audio.Live, queued *queue.Queue) {
	s.details[item.StreamKey()] = live
	s.drop(queued)
}

// Take records what the loaded tracks' live streams set on air since the last look.
//
// A stream that opens while the entry before it plays its last frames sets what is on air before
// its entry is current, and it shows once the entry is. When something came, it drops what was kept
// for the streams whose entries are not in the queue.
//
// Parameters:
//   - tracks: each loaded track with the entry it plays.
//   - queued: the queue.
//
// Returns:
//   - bool: whether something came on air.
func (s *Streams) Take(tracks iter.Seq2[*engine.Track, uint64], queued *queue.Queue) bool {
	came := false

	for track, id := range tracks {
		feed := track.Decoded().Live
		if feed == nil {
			continue
		}

		now, fresh := feed.Take()
		entry, ok := queued.Entry(id)

		if fresh && ok {
			s.onAir[entry.Item.StreamKey()] = now
			came = true
		}
	}

	if came {
		s.drop(queued)
	}

	return came
}

// drop drops the details and what is on air of the streams whose entries are not in the queue.
//
// Parameters:
//   - queued: the queue.
func (s *Streams) drop(queued *queue.Queue) {
	kept := make(map[string]bool, len(queued.Entries))
	for i := range queued.Entries {
		kept[queued.Entries[i].Item.StreamKey()] = true
	}

	maps.DeleteFunc(s.details, func(key string, _ audio.Live) bool { return !kept[key] })
	maps.DeleteFunc(s.onAir, func(key string, _ audio.OnAir) bool { return !kept[key] })
}
