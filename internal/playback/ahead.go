// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/playback/open"
)

// dropNext drops the track queued after the decoding one, if any.
func (c *Controller) dropNext() {
	c.engine.Enqueue(nil)
	c.collect()
}

// finishAhead takes in what the open of the entry to follow the decoding track opened. A track
// that opened is queued to play gaplessly from where it opened, or at once when the decoding
// track has finished meanwhile. An entry that failed is remembered, so later syncs skip it
// without opening it again. The entry after it opens in its place.
//
// Parameters:
//   - ctx: the controller's context, which bounds the next open.
//   - pending: the open the result is for.
//   - res: what the open's goroutine opened.
func (c *Controller) finishAhead(ctx context.Context, pending *open.Opening, res *open.Result) {
	if res.Err != nil {
		at := pending.Entry.ID

		c.failures[at] = res.Err

		c.openAhead(ctx, c.queue.Following(at, c.state.Repeat, false), append(slices.Clip(pending.Failures), res.Err))

		return
	}

	// If the decoding track finished meanwhile, the engine starts this one at once.
	c.engine.EnqueueAt(c.newTrack(pending.Entry.ID, res.Dec, pending.Cancel), res.Start)
	c.collect()
}

// liveFollows reports whether a live stream is the entry to follow the current one, which waits
// for the entry's last frames to decode.
//
// Returns:
//   - bool: whether the entry that plays next is live.
func (c *Controller) liveFollows() bool {
	return c.isLive(c.upcoming(c.queue.Following(c.state.Current, c.state.Repeat, true)))
}

// liveWaits reports whether a queue entry is a live stream that may not open yet, because it would
// sit connected while a track decodes or playback is paused.
//
// Parameters:
//   - id: the entry.
//
// Returns:
//   - bool: whether the entry is live and something plays before it, or playback is paused.
func (c *Controller) liveWaits(id uint64) bool {
	cur, _ := c.engine.Tracks()

	return c.isLive(id) && (cur != nil || c.state.Status != StatusPlaying)
}

// openAhead makes sure the entry to follow the decoding track is queued or opening. That entry
// is want, or else the first entry after it that has not failed to open and is not known to be
// unavailable. It starts where its item resumes, or from its start when it plays the item being
// heard again. The track queued for another entry is dropped at once, so it never plays while
// the right one opens. An open already under way for the right entry goes on. A live stream opens
// only while playing, once the decoding track has finished, because what it holds would otherwise
// go stale while it waits. Once 5 entries in a row have failed, nothing is queued and playback
// ends after the decoding track.
//
// Parameters:
//   - ctx: the controller's context, which bounds the open.
//   - want: the entry that plays next, or 0 for none.
//   - failures: why the entries tried in a row before want failed to open.
func (c *Controller) openAhead(ctx context.Context, want uint64, failures []error) {
	_, next := c.engine.Tracks()

	want = c.upcoming(want)
	if want == 0 || len(failures) >= maxFailures {
		c.jobs.CancelAhead()
		c.dropNext()

		return
	}

	switch {
	case next != nil && c.tracks.ID(next) == want:
		c.jobs.CancelAhead()
	case c.jobs.Ahead() != nil && c.jobs.Ahead().Entry.ID == want:
		// The open under way is for the right entry.
	case c.liveWaits(want):
		c.jobs.CancelAhead()
		c.dropNext()
	default:
		entry, _ := c.queue.Entry(want)

		c.jobs.CancelAhead()
		c.dropNext()

		c.jobs.StartAhead(ctx, &entry, c.aheadOffset(&entry), failures)
	}
}

// syncNext makes sure the engine has the right track queued, or opening, after the one being
// decoded. Entries that fail to open are skipped and remembered, so later calls skip them
// without opening them again. Their failures show once playback reaches the entry after them.
// While the decoding track has finished and the entry to follow it still opens, or is a live
// stream yet to open, the entry being heard is what that entry follows.
//
// Parameters:
//   - ctx: the controller's context, which bounds the opens.
func (c *Controller) syncNext(ctx context.Context) {
	c.forgetFailures()

	var from uint64

	switch cur, _ := c.engine.Tracks(); {
	case cur != nil:
		from = c.tracks.ID(cur)
	case c.jobs.Ahead() != nil, c.state.Status == StatusPlaying && c.jobs.Loading() == nil && c.liveFollows():
		from = c.state.Current
	default:
		return
	}

	c.openAhead(ctx, c.queue.Following(from, c.state.Repeat, true), nil)
}
