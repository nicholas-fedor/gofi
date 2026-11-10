// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"maps"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
)

// isLive reports whether a queue entry plays a live stream.
//
// Parameters:
//   - id: the entry.
//
// Returns:
//   - bool: whether the entry is queued and its item is live.
func (c *Controller) isLive(id uint64) bool {
	entry, ok := c.queue.Entry(id)

	return ok && c.opener.Live(&entry.Item)
}

// recordLive records what a live stream said about itself as it opened, once its track loads for
// entry id. The details show in the state while the stream's entry is current. Like a stream's
// title, they are keyed by the stream rather than the entry, because a stream opens while the
// entry before it plays its last frames. Each stream keeps its own details, so a stream opening
// does not hide those of the current one. They also last while a paused stream has no connection.
//
// Parameters:
//   - id: the entry the track plays.
//   - dec: the track's decoder.
func (c *Controller) recordLive(id uint64, dec *decode.Decoded) {
	entry, ok := c.queue.Entry(id)
	if !ok || dec.Live == nil {
		return
	}

	c.streams[streamKey(entry.Item.Source, entry.Item.Ref)] = dec.Live.Info
	c.dropUnqueued()
}

// released reports whether the current entry is a paused live stream, which holds no connection
// until Resume connects it again.
//
// Returns:
//   - bool: whether the entry is paused and live, with nothing of it opening or being heard.
func (c *Controller) released() bool {
	return c.state.Status == StatusPaused && c.loading == nil && c.isLive(c.state.Current) &&
		c.engine.Position(c.sink.Buffered()).Track == nil
}

// takeTitles records the titles the loaded tracks' live streams set since the last look,
// keyed by the stream as their details are. A stream that opens while the entry before it plays
// its last frames sets titles before its entry is current, and the title on air shows once it is.
//
// Returns:
//   - bool: whether a title came.
func (c *Controller) takeTitles() bool {
	came := false

	for track, id := range c.tracks.All() {
		feed := track.Decoded().Live
		if feed == nil {
			continue
		}

		title, fresh := feed.Title()
		entry, ok := c.queue.Entry(id)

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
	queued := make(map[string]bool, len(c.queue.Entries))
	for i := range c.queue.Entries {
		queued[streamKey(c.queue.Entries[i].Item.Source, c.queue.Entries[i].Item.Ref)] = true
	}

	maps.DeleteFunc(c.streams, func(key string, _ audio.Live) bool { return !queued[key] })
	maps.DeleteFunc(c.titles, func(key, _ string) bool { return !queued[key] })
}
