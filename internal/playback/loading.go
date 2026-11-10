// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
)

// maxFailures is how many entries in a row may fail to open before playback gives up, so a
// queue of entries that all fail, such as the songs of a server that went away, stops rather
// than trying every one.
const maxFailures = 5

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
func (c *Controller) failLoad(ctx context.Context, pending *open.Opening, err error) {
	at := pending.Entry.ID
	failures := append(slices.Clip(pending.Failures), err)

	c.failures[at] = err
	c.state.Err = joined(failures)

	next := c.playable(c.queue.Following(at, c.state.Repeat, false), pending.Chosen)
	if next == 0 || next == pending.Chosen || len(failures) >= maxFailures {
		c.resumeAt = open.AtResume
		c.state.Status = StatusStopped
		c.state.Loading = false
		c.state.Position = 0
		c.state.Gain = replaygain.Applied{DB: 0, Peak: 0, Source: replaygain.SourceNone, Limited: false}
		c.state.Current, c.state.Duration = 0, 0

		if chosen, ok := c.queue.Entry(pending.Chosen); ok {
			c.state.Current, c.state.Duration = chosen.ID, chosen.Item.Duration
		}

		return
	}

	entry, _ := c.queue.Entry(next)

	c.openCurrent(ctx, &entry, open.AtResume, failures, pending.Chosen)

	c.state.Current = next
	c.state.Position = 0
	c.state.Duration = entry.Item.Duration
	c.state.Gain = c.gains.For(c.queue, next)
}

// finishOpen takes in what an open's goroutine opened. For the current entry, it loads the entry,
// or tries the next one when it failed. For the entry to follow the decoding track, it queues the
// entry, or tries the next one. A result for an open that was abandoned is closed and dropped.
//
// Parameters:
//   - ctx: the controller's context, which bounds the opens that follow.
//   - res: what the open's goroutine opened.
func (c *Controller) finishOpen(ctx context.Context, res *open.Result) {
	pending, current := c.jobs.Take(res)

	if pending == nil {
		return
	}

	switch {
	case !current:
		c.finishAhead(ctx, pending, res)
	case res.Err != nil:
		c.failLoad(ctx, pending, res.Err)
	default:
		c.finishLoad(ctx, pending, res.Dec, res.Start)
	}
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
func (c *Controller) finishLoad(ctx context.Context, pending *open.Opening, dec *decode.Decoded, start time.Duration) {
	id := pending.Entry.ID
	track := c.newTrack(id, dec, pending.Cancel)

	c.sink.Flush(func() { c.engine.Load(track, start) })
	c.collect()

	delete(c.failures, id)

	c.ended = nil
	c.resumeAt = open.AtResume
	c.state.Loading = false
	c.state.Err = joined(pending.Failures)
	c.state.Current = id

	shown := c.state.Position

	c.state.Position = start
	c.state.Duration = c.length(id, track)
	c.state.Gain = c.gains.Of(track)

	if pending.Seek && pending.Target != start {
		err := c.seekHeard(ctx, pending.Target, nil)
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

	c.jobs.StartLoading(ctx, entry, offset, failures, chosen)

	c.state.Loading = true
}

// promote makes the entry opening to follow the decoding track the current entry, once the
// decoding track has been heard to its end before that entry opened. The state shows the entry
// as loading. The failures of what playback skipped on the way show in the state, as when
// playback moves on by itself.
func (c *Controller) promote() {
	pending := c.jobs.Promote()

	c.sink.Pause()

	pending.Failures = c.moved(c.state.Current, pending.Entry.ID)
	pending.Chosen = pending.Entry.ID

	c.state.Loading = true
	c.state.Position = 0
	c.state.Duration = pending.Entry.Item.Duration
	c.state.Gain = c.gains.For(c.queue, pending.Entry.ID)
}

// begin starts opening entry id at offset, to make it the only loaded track with the transport
// set to status, playing or paused. The track playing stops at once, so it never plays on out of
// sight. The state shows the entry as current and loading until it opens. Its position shows
// offset, or 0 while it is to start where its item resumes. A pause or a seek made meanwhile
// applies once it opens.
//
// When the entry fails to open, the entries after it in play order are tried where their items
// resume until one opens. Entries known to be unavailable are passed over. Playback gives up at
// the end of the queue or back at this entry. It also gives up once 5 entries in a row failed.
// The failures show in the state while the entry that opened plays, or once playback gives up.
//
// Parameters:
//   - ctx: the controller's context, which bounds the opens.
//   - id: the entry.
//   - offset: where to start it, or -1 for where its item resumes.
//   - status: [StatusPlaying] or [StatusPaused].
//
// Returns:
//   - error: [ErrNotFound] for an entry that is not queued.
func (c *Controller) begin(ctx context.Context, id uint64, offset time.Duration, status Status) error {
	entry, ok := c.queue.Entry(id)
	if !ok {
		return ErrNotFound
	}

	c.stopPlayback()

	c.ended = nil
	c.state.Status = status
	c.state.Err = nil
	c.state.Current = id
	c.state.Position = max(offset, 0)
	c.state.Duration = entry.Item.Duration
	c.state.Gain = c.gains.For(c.queue, id)

	c.openCurrent(ctx, &entry, offset, nil, id)

	return nil
}

// forgetFailures forgets the failures of entries that left the queue.
func (c *Controller) forgetFailures() {
	for id := range c.failures {
		if _, ok := c.queue.Entry(id); !ok {
			delete(c.failures, id)
		}
	}
}

// moved updates the state for playback that moved by itself from entry from to entry to, or to
// 0 when the queue ran out. The failures of what playback skipped on the way replace the state's
// error: the stream of from that failed while it played, and the entries after it that failed to
// open. Any other failure is cleared, since playback has moved on from it.
//
// Parameters:
//   - from: the entry that was current.
//   - to: the entry now current, or 0.
//
// Returns:
//   - []error: the failures of what playback skipped, first first.
func (c *Controller) moved(from, to uint64) []error {
	failures := c.ended

	c.ended = nil

	if _, ok := c.queue.Entry(from); ok && len(c.failures) > 0 {
		at := c.queue.Following(from, c.state.Repeat, true)

		for range len(c.queue.Order) {
			if at == 0 || at == to {
				break
			}

			if err, failed := c.failures[at]; failed {
				failures = append(failures, err)
			}

			at = c.queue.Following(at, c.state.Repeat, false)
		}
	}

	c.state.Err = joined(failures)
	c.state.Current = to

	return failures
}

// setTransport starts output for [StatusPlaying] and pauses it for any other status.
//
// Parameters:
//   - status: [StatusPlaying] or [StatusPaused].
func (c *Controller) setTransport(status Status) {
	if status == StatusPlaying {
		c.sink.Play()
	} else {
		c.sink.Pause()
	}

	c.state.Status = status
}

// startPaused starts opening entry id at offset, to make it the only loaded track with output
// paused. The track playing stops at once. When the entry fails to open, the entries after it in
// play order are tried until one opens. A live stream opens only on resume.
//
// Parameters:
//   - ctx: the controller's context, which bounds the opens.
//   - id: the entry.
//   - offset: where to start it, or -1 for where its item resumes. A live stream shows it as its
//     position until it opens.
//
// Returns:
//   - error: [ErrNotFound] for an entry that is not queued.
func (c *Controller) startPaused(ctx context.Context, id uint64, offset time.Duration) error {
	return c.begin(ctx, id, offset, StatusPaused)
}

// startPlaying starts opening entry id at offset, to make it the only loaded track and play it.
// The track playing stops at once. When the entry fails to open, the entries after it in play
// order are tried until one opens.
//
// Parameters:
//   - ctx: the controller's context, which bounds the opens.
//   - id: the entry.
//   - offset: where to start it, or -1 for where its item resumes.
//
// Returns:
//   - error: [ErrNotFound] for an entry that is not queued.
func (c *Controller) startPlaying(ctx context.Context, id uint64, offset time.Duration) error {
	return c.begin(ctx, id, offset, StatusPlaying)
}

// joined returns failures as one error: nil for none, the failure itself for one, and their
// join for more, which [errors.As] reads in order.
//
// Parameters:
//   - failures: the failures, first first.
//
// Returns:
//   - error: the error.
func joined(failures []error) error {
	switch len(failures) {
	case 0:
		return nil
	case 1:
		return failures[0]
	default:
		return errors.Join(failures...)
	}
}
