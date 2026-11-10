// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
)

// failLoad records why the current entry failed to open. Then it opens the entry after it in
// play order where its item resumes, and the state shows that entry as current while it opens.
// It passes over the entries known to be unavailable without counting them. Playback gives up at
// the end of the queue, back at the entry it was asked to start, or once 5 entries in a row
// failed. It then stops with the chosen entry current and the failures in the state. Resume
// tries that entry again. A chosen entry that left the queue meanwhile leaves none current.
//
// Parameters:
//   - ctx: the controller's context, which bounds the next open.
//   - pending: the open that failed.
//   - err: the failure, a [*queue.PlayError].
func (c *Controller) failLoad(ctx context.Context, pending *opening, err error) {
	at := pending.entry.ID
	failures := append(slices.Clip(pending.failures), err)

	c.failures[at] = err
	c.state.Err = joined(failures)

	next := c.playable(c.queue.Following(at, c.state.Repeat, false), pending.chosen)
	if next == 0 || next == pending.chosen || len(failures) >= maxFailures {
		c.resumeAt = atResume
		c.state.Status = StatusStopped
		c.state.Loading = false
		c.state.Position = 0
		c.state.Gain = replaygain.Applied{DB: 0, Peak: 0, Source: replaygain.SourceNone, Limited: false}
		c.state.Current, c.state.Duration = 0, 0

		if chosen, ok := c.queue.Entry(pending.chosen); ok {
			c.state.Current, c.state.Duration = chosen.ID, chosen.Item.Duration
		}

		return
	}

	entry, _ := c.queue.Entry(next)

	c.openCurrent(ctx, &entry, atResume, failures, pending.chosen)

	c.state.Current = next
	c.state.Position = 0
	c.state.Duration = entry.Item.Duration
	c.state.Gain = c.gains.For(c.queue, next)
}

// finishLoad makes the decoder the current entry opened into the only loaded track, at a frame
// boundary, with the position where it opened. It sets the transport to the status the state
// holds, which a pause made while the entry opened changed. A seek made meanwhile moves the
// track at this point. It moves in place, or by reopening when it cannot seek in place, as a
// seek in a playing track does. The failures of the entries tried before it show in the state.
//
// Parameters:
//   - ctx: the controller's context, which bounds a reopen and the open of the next entry.
//   - pending: the open.
//   - dec: the decoder it opened.
//   - start: where dec starts in the track.
func (c *Controller) finishLoad(ctx context.Context, pending *opening, dec *decode.Decoded, start time.Duration) {
	id := pending.entry.ID
	track := c.newTrack(id, dec, pending.cancel)

	c.sink.Flush(func() { c.engine.Load(track, start) })
	c.collect()

	delete(c.failures, id)

	c.ended = nil
	c.resumeAt = atResume
	c.state.Loading = false
	c.state.Err = joined(pending.failures)
	c.state.Current = id

	shown := c.state.Position

	c.state.Position = start
	c.state.Duration = c.length(id, track)
	c.state.Gain = c.gains.Of(track)

	if pending.seek && pending.target != start {
		err := c.seekHeard(ctx, pending.target, nil)
		if err != nil {
			// The seek was answered when it was made. So a track that cannot seek plays on from
			// where it opened, as one that cannot seek at all stays where it is.
			c.state.Position = start
		}
	}

	// An entry that opened elsewhere than the state showed, such as an episode that resumes, has
	// moved other than by playing.
	if c.state.Position != shown {
		c.state.Seeks++
	}

	c.setTransport(c.state.Status)
	c.syncNext(ctx)
}

// openCurrent starts opening entry as the current one, which the state shows as loading. A paused
// live stream opens only on resume instead, because what it holds would go stale meanwhile.
//
// Parameters:
//   - ctx: the controller's context, which bounds the open.
//   - entry: the entry.
//   - offset: where to start it, or -1 for where its item resumes.
//   - failures: why the entries tried in a row before this one failed to open.
//   - chosen: the entry playback was asked to start.
func (c *Controller) openCurrent(
	ctx context.Context, entry *queue.Entry, offset time.Duration, failures []error, chosen uint64,
) {
	if c.state.Status == StatusPaused && c.opener.Live(&entry.Item) {
		c.state.Loading = false

		return
	}

	c.loading = c.startOpen(ctx, entry, offset, failures)
	c.loading.chosen = chosen

	c.state.Loading = true
}

// promote makes the entry opening to follow the decoding track the current entry, once the
// decoding track has been heard to its end before that entry opened. The state shows the entry
// as loading. The failures of what playback skipped on the way show in the state, as when
// playback moves on by itself.
func (c *Controller) promote() {
	pending := c.ahead

	c.ahead = nil

	c.sink.Pause()

	pending.failures = c.moved(c.state.Current, pending.entry.ID)
	pending.chosen = pending.entry.ID
	c.loading = pending

	c.state.Loading = true
	c.state.Position = 0
	c.state.Duration = pending.entry.Item.Duration
	c.state.Gain = c.gains.For(c.queue, pending.entry.ID)
}

// seekLoading makes a seek wait for the current entry, which is opening, to open, and shows its
// target as the position meanwhile.
//
// Parameters:
//   - pos: the position to seek to.
func (c *Controller) seekLoading(pos time.Duration) {
	c.loading.seek, c.loading.target = true, pos
	c.state.Position = pos
}
