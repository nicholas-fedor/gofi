// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
)

// dropNext drops the track queued after the decoding one, if any.
func (c *Controller) dropNext() {
	c.engine.EnqueueAt(nil, 0)
	c.collect()
}

// finishAhead takes in what the open of the entry to follow the decoding track opened.
//
// A track that opened is queued to play gaplessly from where it opened, or at once when the
// decoding track has finished meanwhile. An entry that failed is remembered, so later syncs skip it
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

// liveFollows reports whether a live stream is the entry to follow the current one, which waits for
// the entry's last frames to decode.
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

// openAhead makes sure the entry to follow the decoding track is queued or opening.
//
// That entry is the one passed in, or else the first entry after it that has not failed to open and
// is not known to be unavailable. It starts where its item resumes, or from its start when it plays
// the item being heard again.
//
// The track queued for another entry is dropped at once, so it never plays while the right one
// opens. An open already under way for the right entry goes on.
//
// A live stream opens only while playing, once the decoding track has finished, because what it
// holds would otherwise go stale while it waits.
//
// Once 5 entries in a row have failed, nothing is queued and playback ends after the decoding
// track.
//
// Parameters:
//   - ctx: the controller's context, which bounds the open.
//   - want: the entry that plays next, or 0 for none.
//   - failures: why the entries tried in a row before this one failed to open.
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
// decoded.
//
// Entries that fail to open are skipped and remembered, so later calls skip them without opening
// them again. Their failures show once playback reaches the entry after them. While the decoding
// track has finished and the entry to follow it still opens, or is a live stream yet to open, the
// entry being heard is what that entry follows.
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

	if c.state.Sleep.TrackEnd {
		// Playback stops at the end of this track, so nothing follows it.
		c.openAhead(ctx, 0, nil)

		return
	}

	c.openAhead(ctx, c.queue.Following(from, c.state.Repeat, true), nil)
}

// collect closes the tracks the engine finished with on a worker.
//
// It logs each track that played damaged.
//
// It records the failures of streams that failed while they played, which show in the state at
// once. A failure shows again once playback moves on from the entry, as the reason the entry
// stopped short.
func (c *Controller) collect() {
	for _, done := range c.engine.TakeFinished() {
		entry, _ := c.queue.Entry(c.tracks.ID(done.Track))

		if silent := done.Track.Decoded().DamagedTime(); silent > 0 {
			c.log.Warn().Str("title", entry.Item.Title).Dur("silent", silent).
				Msg("the track is damaged, so silence takes the place of the damaged audio")
		}

		if done.Err != nil {
			err := &queue.PlayError{Err: done.Err, Op: "play", Title: entry.Item.Title, ID: entry.ID}

			c.ended = append(c.ended, err)
			c.state.Err = err
		}

		c.tracks.Retire(done.Track)
	}
}

// follow updates the current entry and position from what is being heard.
//
// While a seek waits for its track to reopen, the position shows the target of the seek. A seek
// whose track is not heard any more is abandoned.
//
// Moving on to another entry, or running out of queue, replaces the state's error with the failures
// of what playback skipped on the way.
//
// While the current entry opens, nothing is heard and the state stands. Once the last decoded track
// has been heard while the entry to follow it still opens, that entry becomes current and loading.
//
// Parameters:
//   - pos: the track being heard and how far it has played.
func (c *Controller) follow(pos engine.Position) {
	if r := c.jobs.Reopening(); r != nil && pos.Track != r.Heard {
		c.jobs.CancelReopen(engine.ErrNotCurrent)
	}

	c.state.Reconnecting = pos.Track != nil && pos.Track.Reconnecting()

	switch {
	case pos.Track != nil:
		if id := c.tracks.ID(pos.Track); id != c.state.Current {
			c.moved(c.state.Current, id)
		}

		c.state.Position = pos.Elapsed
		c.state.Duration = c.length(c.state.Current, pos.Track)
		c.state.Gain = c.gains.Of(pos.Track)
		c.state.Revision = pos.Track.Decoded().Revision

		if r := c.jobs.Reopening(); r != nil {
			c.state.Position = r.Target
		}
	case c.jobs.Loading() != nil:
		// The current entry opens, so nothing of it plays yet.
	case c.state.Status == StatusPlaying:
		c.heardAll()
	default:
	}
}

// heardAll moves playback on once nothing is heard while it plays, in three cases:
//   - the decoding track's first frames may not have been heard yet.
//   - the entry to follow the last decoded track may still open, which makes it current and
//     loading.
//   - the queue ran out and playback stops or the sleep timer stops it at the end of this track.
func (c *Controller) heardAll() {
	cur, _ := c.engine.Tracks()

	switch {
	case cur != nil:
		// The decoding track's first frames have not been heard yet.
	case c.jobs.Ahead() != nil:
		c.promote()
	default:
		// The queue ran out, or the sleep timer stopped it at the end of this track, and its last
		// audio has been heard. With the timer, the queue waits at the entry that follows, and
		// otherwise Resume starts over.
		var next uint64

		if c.state.Sleep.TrackEnd {
			next = c.queue.Following(c.state.Current, c.state.Repeat, true)
			c.state.Sleep = sleep.Timer{At: time.Time{}, TrackEnd: false}
		}

		c.stopPlayback()
		c.moved(c.state.Current, next)
	}
}

// length returns how long entry id plays. That is the decoded length, or the length its metadata
// gives when the stream does not say, such as with many remote MP3 streams.
//
// Parameters:
//   - id: the entry.
//   - track: the entry's open track.
//
// Returns:
//   - [time.Duration]: the length, or 0 when neither the track nor the entry tells it.
func (c *Controller) length(id uint64, track *engine.Track) time.Duration {
	decoded := track.Decoded().Duration()
	if decoded > 0 {
		return decoded
	}

	entry, ok := c.queue.Entry(id)
	if !ok {
		return 0
	}

	return entry.Item.Duration
}

// refresh updates the state from the engine and sink, and reports whether anything changed.
//
// Returns:
//   - bool: whether the state differs from before the call.
func (c *Controller) refresh() bool {
	before := c.state

	err := c.sink.Err()
	if err != nil && c.state.Status != StatusStopped {
		c.stopPlayback()

		c.state.Err = err
	}

	pos := c.engine.Position(c.sink.Buffered())

	c.follow(pos)
	c.tracks.Prune(pos.Track, c.gains.Forget)

	return c.state.Current != before.Current || c.state.Position != before.Position ||
		c.state.Status != before.Status || c.state.Gain != before.Gain || !errors.Is(c.state.Err, before.Err) ||
		c.state.Reconnecting != before.Reconnecting || c.state.Loading != before.Loading
}

// syncGain brings the gain of the tracks the engine decodes in line with the settings and the
// queue. While the current entry opens, the state shows the gain it plays at once it opens, under
// the settings now.
func (c *Controller) syncGain() {
	if loading := c.jobs.Loading(); loading != nil {
		c.state.Gain = c.gains.For(c.queue, loading.Entry.ID)
	}

	c.gains.Sync(c.engine, c.queue, c.tracks.ID)
}

// newTrack wraps a decoder for entry id at the entry's ReplayGain and records it as loaded.
//
// Parameters:
//   - id: the entry the decoder plays.
//   - dec: the decoder.
//   - cancel: ends the context the decoder's stream was opened under, which bounds the stream for
//     as long as it plays, once the track closes.
//
// Returns:
//   - *engine.Track: the track.
func (c *Controller) newTrack(id uint64, dec *decode.Decoded, cancel context.CancelFunc) *engine.Track {
	gain := c.gains.For(c.queue, id)
	track := engine.NewTrack(dec, gain.Multiplier())

	c.tracks.Add(track, id, cancel)
	c.gains.Keep(track, gain)

	// A live stream's details show in the state while its entry is current.
	if entry, ok := c.queue.Entry(id); ok && dec.Live != nil {
		c.streams.Record(&entry.Item, dec.Live.Info, c.queue)
	}

	return track
}

// aheadOffset returns where the entry to follow the decoding track starts, which is where its item
// resumes. An entry that plays the item being heard again starts from its start instead, since that
// item was heard to its end.
//
// Parameters:
//   - entry: the entry to follow the decoding track.
//
// Returns:
//   - [time.Duration]: 0, or -1 for where its item resumes.
func (c *Controller) aheadOffset(entry *queue.Entry) time.Duration {
	id := c.state.Current

	if cur, _ := c.engine.Tracks(); cur != nil {
		id = c.tracks.ID(cur)
	}

	heard, ok := c.queue.Entry(id)
	if ok && heard.Item.StreamKey() == entry.Item.StreamKey() {
		return 0
	}

	return open.AtResume
}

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

// released reports whether the current entry is a paused live stream, which has no connection until
// Resume connects it again.
//
// Returns:
//   - bool: whether the entry is paused and live, with nothing of it opening or being heard.
func (c *Controller) released() bool {
	return c.state.Status == StatusPaused && c.jobs.Loading() == nil && c.isLive(c.state.Current) &&
		c.engine.Position(c.sink.Buffered()).Track == nil
}
