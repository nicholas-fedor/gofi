// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"maps"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// Stream is what a live stream, such as an internet radio station, says about itself when it
// opens. Each field is its zero value when the stream does not say.
type Stream struct {
	// Name is the stream's own name, such as SomaFM: Groove Salad.
	Name string
	// Genre is the stream's genre, such as Ambient.
	Genre string
	// Description is the stream's description, such as Ambient beats & grooves.
	Description string
	// Format is how the stream is encoded. A stream reports its codec and bitrate.
	Format media.Format
	// Variable reports whether the bitrate follows the music, as a lossless stream's does, so
	// Format.Bitrate is only approximate.
	Variable bool
	// ICY reports whether the stream sends ICY metadata, which carries the titles of what is on
	// air.
	ICY bool
}

// SetStream records what a live stream said about itself when it opened. It shows in the state
// while the stream's entry is current. Like a stream title, it is keyed by the stream rather
// than the entry, because the stream of the next entry opens ahead of time for gapless playback.
// Each stream keeps its own details, so the next entry's stream opening does not hide those of
// the current one. Details of streams no queue entry plays are dropped.
//
// Parameters:
//   - ctx: bounds the call.
//   - source: the item's source, such as radio.
//   - ref: the item's reference within its source.
//   - stream: what the stream said.
//
// Returns:
//   - error: the controller has stopped or ctx ended.
func (c *Controller) SetStream(ctx context.Context, source, ref string, stream Stream) error {
	return c.do(ctx, func(context.Context) error {
		c.streams[streamKey(source, ref)] = stream
		c.dropUnqueued()

		return nil
	})
}

// dropUnqueued drops the details and titles of the streams no queue entry plays.
func (c *Controller) dropUnqueued() {
	queued := make(map[string]bool, len(c.queue.entries))
	for i := range c.queue.entries {
		queued[streamKey(c.queue.entries[i].Item.Source, c.queue.entries[i].Item.Ref)] = true
	}

	maps.DeleteFunc(c.streams, func(key string, _ Stream) bool { return !queued[key] })
	maps.DeleteFunc(c.titles, func(key, _ string) bool { return !queued[key] })
}
