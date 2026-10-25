// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"maps"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// recordLive records what a live stream said about itself as it opened, once its track loads for
// entry id. The details show in the state while the stream's entry is current. Like a stream's
// title, they are keyed by the stream rather than the entry, because the next entry's stream
// opens ahead of time for gapless playback. Each stream keeps its own details, so the next
// entry's stream opening does not hide those of the current one.
//
// Parameters:
//   - id: the entry the track plays.
//   - dec: the track's decoder.
func (c *Controller) recordLive(id uint64, dec *decode.Decoded) {
	entry, ok := c.queue.entry(id)
	if !ok || dec.Live == nil {
		return
	}

	c.streams[streamKey(entry.Item.Source, entry.Item.Ref)] = dec.Live.Info
	c.dropUnqueued()
}

// takeTitles records the titles the loaded tracks' live streams set since the last look,
// keyed by the stream as their details are. A track opened ahead of time for gapless playback
// sets titles before its entry is current, and the title on air shows once it is.
//
// Returns:
//   - bool: whether a title came.
func (c *Controller) takeTitles() bool {
	came := false

	for track, id := range c.loaded {
		feed := track.Decoded().Live
		if feed == nil {
			continue
		}

		title, fresh := feed.Title()
		entry, ok := c.queue.entry(id)

		if fresh && ok {
			c.titles[streamKey(entry.Item.Source, entry.Item.Ref)] = title
			came = true
		}
	}

	if came {
		c.dropUnqueued()
	}

	return came
}

// dropUnqueued drops the details and titles of the streams no queue entry plays.
func (c *Controller) dropUnqueued() {
	queued := make(map[string]bool, len(c.queue.entries))
	for i := range c.queue.entries {
		queued[streamKey(c.queue.entries[i].Item.Source, c.queue.entries[i].Item.Ref)] = true
	}

	maps.DeleteFunc(c.streams, func(key string, _ media.Live) bool { return !queued[key] })
	maps.DeleteFunc(c.titles, func(key, _ string) bool { return !queued[key] })
}
