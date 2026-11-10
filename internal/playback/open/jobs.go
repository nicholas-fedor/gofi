// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package open

import (
	"context"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// Opening is an entry opening on a goroutine of its own, so the controller keeps answering
// while a slow source answers. It is either the current entry, which the state shows as
// loading, or the entry to follow the decoding track for gapless playback.
type Opening struct {
	// Cancel ends the open. Once the entry opened, it also ends the stream it opened.
	Cancel context.CancelFunc
	// Failures are why the entries tried in a row before this one failed to open, first first.
	Failures []error
	// Entry is the entry, as it was queued when the open started.
	Entry queue.Entry
	// gen tells this open's result from those of the opens before it.
	gen uint64
	// Chosen is the entry playback was asked to start, which stays current when nothing opens.
	// It is 0 for an open of the entry to follow the decoding track.
	Chosen uint64
	// Target is where a seek made while the current entry opens moves it once it opens.
	Target time.Duration
	// Seek reports whether a seek made while the current entry opens waits for it.
	Seek bool
}

// Reopen is a seek waiting for its track to open at the new position on a goroutine of its own.
type Reopen struct {
	// Heard is the track the seek replaces.
	Heard *engine.Track
	// Cancel ends the open.
	Cancel context.CancelFunc
	// Reply receives the seek's result, or is nil when nobody waits for it.
	Reply chan error
	// seq tells this seek's result from those of the seeks it replaced.
	seq uint64
	// ID is the entry being sought in.
	ID uint64
	// Target is the position sought, which the state shows until the track reopens.
	Target time.Duration
}

// Result is what an open's or a reopen's goroutine opened.
type Result struct {
	// Dec is the decoder, or nil on failure.
	Dec *decode.Decoded
	// Err is the failure. An open's failure is a [*queue.PlayError].
	Err error
	// gen names the open or the seek the result is for.
	gen uint64
	// Start is where Dec starts in the track.
	Start time.Duration
}

// Jobs runs the opens of the current entry and of the entry to follow it, and the reopen of a
// seek, each on a goroutine of its own. It holds no lock, so only the playback controller's
// goroutine may use it. The goroutines read none of its state.
type Jobs struct {
	// opener opens the items.
	opener ItemOpener
	// resumer says where items resume, or is nil.
	resumer queue.Resumer
	// workers tracks the open and reopen goroutines.
	workers *sync.WaitGroup
	// opened receives what each open's goroutine opened.
	opened chan Result
	// reopened receives what each reopen's goroutine opened.
	reopened chan Result
	// loading is the open of the current entry while it opens, or nil.
	loading *Opening
	// ahead is the open of the entry to follow the decoding track while it opens, or nil.
	ahead *Opening
	// reopening is the seek waiting for its track to reopen, or nil.
	reopening *Reopen
	// openGen numbers the opens, so a result can be matched to its open.
	openGen uint64
	// reopenSeq numbers the reopens, so a result can be matched to its seek.
	reopenSeq uint64
}

// NewJobs returns jobs with nothing under way.
//
// Parameters:
//   - opener: opens the items.
//   - resumer: says where items resume, or nil when every item starts from its start.
//   - workers: tracks the goroutines the jobs start, so a shutdown can wait for them.
//
// Returns:
//   - *Jobs: the jobs.
func NewJobs(opener ItemOpener, resumer queue.Resumer, workers *sync.WaitGroup) *Jobs {
	return &Jobs{
		opener: opener, resumer: resumer, workers: workers,
		opened: make(chan Result), reopened: make(chan Result),
		loading: nil, ahead: nil, reopening: nil, openGen: 0, reopenSeq: 0,
	}
}

// Ahead returns the open of the entry to follow the decoding track.
//
// Returns:
//   - *Opening: the open, or nil when none is under way.
func (j *Jobs) Ahead() *Opening {
	return j.ahead
}

// CancelAhead abandons the open of the entry to follow the decoding track, if any. Its result is
// closed when it comes.
func (j *Jobs) CancelAhead() {
	if j.ahead != nil {
		j.ahead.Cancel()

		j.ahead = nil
	}
}

// CancelLoading abandons the open of the current entry, if any. Its result is closed when it
// comes.
func (j *Jobs) CancelLoading() {
	if j.loading != nil {
		j.loading.Cancel()

		j.loading = nil
	}
}

// CancelOpens abandons the opens of the current entry and of the entry to follow it. Their
// results are closed when they come.
func (j *Jobs) CancelOpens() {
	j.CancelLoading()
	j.CancelAhead()
}

// CancelReopen abandons the seek waiting for its track to reopen, if any, and answers it.
//
// Parameters:
//   - err: the answer, nil for a seek a later seek replaced.
func (j *Jobs) CancelReopen(err error) {
	pending := j.reopening
	if pending == nil {
		return
	}

	j.reopening = nil

	pending.Cancel()
	pending.Answer(err)
}

// Loading returns the open of the current entry.
//
// Returns:
//   - *Opening: the open, or nil when none is under way.
func (j *Jobs) Loading() *Opening {
	return j.loading
}

// Opened returns the channel each open's result comes on. Hand each result to [Jobs.Take].
//
// Returns:
//   - <-chan Result: the results.
func (j *Jobs) Opened() <-chan Result {
	return j.opened
}

// Promote makes the open of the entry to follow the decoding track the open of the current
// entry, once the decoding track has been heard to its end before that entry opened.
//
// Returns:
//   - *Opening: the open, which the caller fills in as the current entry's.
func (j *Jobs) Promote() *Opening {
	pending := j.ahead

	j.ahead = nil
	j.loading = pending

	return pending
}

// Reopened returns the channel each reopen's result comes on. Hand each result to
// [Jobs.TakeReopen].
//
// Returns:
//   - <-chan Result: the results.
func (j *Jobs) Reopened() <-chan Result {
	return j.reopened
}

// Reopening returns the seek waiting for its track to reopen.
//
// Returns:
//   - *Reopen: the seek, or nil when none waits.
func (j *Jobs) Reopening() *Reopen {
	return j.reopening
}

// StartAhead starts opening entry, to follow the decoding track, as [Jobs.StartLoading] does.
//
// Parameters:
//   - ctx: the controller's context, which bounds the open and the stream it opens.
//   - entry: the entry.
//   - offset: where to start, or [AtResume] for where its item resumes.
//   - failures: why the entries tried in a row before this one failed to open.
func (j *Jobs) StartAhead(ctx context.Context, entry *queue.Entry, offset time.Duration, failures []error) {
	j.ahead = j.start(ctx, entry, offset, failures)
}

// StartLoading starts opening entry as the current one at offset, on a goroutine of its own. Its
// result comes on [Jobs.Opened]. When the open is abandoned first, the goroutine closes what it
// opened instead. A track that cannot seek in place opens partway through when its source can
// open it there, such as a remote song resumed after a restore.
//
// Parameters:
//   - ctx: the controller's context, which bounds the open and the stream it opens.
//   - entry: the entry.
//   - offset: where to start, or [AtResume] for where its item resumes, which the goroutine
//     asks the [queue.Resumer].
//   - failures: why the entries tried in a row before this one failed to open.
//   - chosen: the entry playback was asked to start.
func (j *Jobs) StartLoading(
	ctx context.Context, entry *queue.Entry, offset time.Duration, failures []error, chosen uint64,
) {
	j.loading = j.start(ctx, entry, offset, failures)
	j.loading.Chosen = chosen
}

// StartReopen starts opening the heard track's item at pos on a goroutine of its own, and its
// result comes on [Jobs.Reopened]. A seek already waiting is replaced. Its request is canceled
// and answered with nil. Only the latest seek's track comes back.
//
// Parameters:
//   - ctx: the controller's context, which bounds the open.
//   - heard: the track being heard.
//   - id: the entry the track plays.
//   - item: the entry's item.
//   - pos: the position to seek to.
//   - reply: receives the seek's result once the track reopens, or nil when nobody waits.
func (j *Jobs) StartReopen(
	ctx context.Context, heard *engine.Track, id uint64, item *queue.Item, pos time.Duration, reply chan error,
) {
	j.CancelReopen(nil)

	openCtx, cancel := context.WithCancel(ctx)

	j.reopenSeq++

	seq, opener, results, opened := j.reopenSeq, j.opener, j.reopened, *item

	j.reopening = &Reopen{Heard: heard, Cancel: cancel, Reply: reply, seq: seq, ID: id, Target: pos}

	j.workers.Go(func() {
		dec, start, err := reopenGuarded(openCtx, opener, &opened, pos)

		select {
		case results <- Result{Dec: dec, Err: err, gen: seq, Start: start}:
		case <-openCtx.Done():
			closeDecoded(dec)
		}
	})
}

// Take takes in an open's result and reports which open it is for. A failed open is canceled
// and what it opened is closed. A result for neither open, which was abandoned meanwhile, is
// closed and dropped.
//
// Parameters:
//   - res: the result.
//
// Returns:
//   - *Opening: the open the result is for, or nil when it is for neither open.
//   - bool: true when the open is the current entry's, false when it is the open of the entry
//     to follow the decoding track or of neither.
func (j *Jobs) Take(res *Result) (*Opening, bool) {
	var (
		pending *Opening
		current bool
	)

	switch {
	case j.loading != nil && j.loading.gen == res.gen:
		pending, current = j.loading, true
		j.loading = nil
	case j.ahead != nil && j.ahead.gen == res.gen:
		pending = j.ahead
		j.ahead = nil
	default:
		closeDecoded(res.Dec)

		return nil, false
	}

	if res.Err != nil {
		closeDecoded(res.Dec)
		pending.Cancel()
	}

	return pending, current
}

// TakeReopen takes in a reopen's result. A result for a seek that was replaced or abandoned is
// closed and dropped. A failed reopen is canceled.
//
// Parameters:
//   - res: the result.
//
// Returns:
//   - *Reopen: the seek the result is for, or nil when it is stale.
func (j *Jobs) TakeReopen(res *Result) *Reopen {
	pending := j.reopening
	if pending == nil || res.gen != pending.seq {
		closeDecoded(res.Dec)

		return nil
	}

	j.reopening = nil

	if res.Err != nil {
		pending.Cancel()
	}

	return pending
}

// start starts opening entry at offset on a goroutine of its own. Its result comes on
// [Jobs.Opened]. When the open is abandoned first, the goroutine closes what it opened instead.
// It asks the opener whether the item opens partway through here, on the controller's goroutine.
//
// Parameters:
//   - ctx: the controller's context, which bounds the open and the stream it opens.
//   - entry: the entry.
//   - offset: where to start, or [AtResume] for where its item resumes.
//   - failures: why the entries tried in a row before this one failed to open.
//
// Returns:
//   - *Opening: the open.
func (j *Jobs) start(ctx context.Context, entry *queue.Entry, offset time.Duration, failures []error) *Opening {
	openCtx, cancel := context.WithCancel(ctx)

	job := openJob{opener: j.opener, resumer: nil, entry: *entry, offset: max(offset, 0), partway: false}
	if offset == AtResume {
		job.resumer = j.resumer
	}

	// Where an entry resumes is known only on the open's goroutine, so every open its source
	// can start partway through may start there.
	job.partway = j.opener.CanOpenAt(&entry.Item)

	j.openGen++

	gen, results := j.openGen, j.opened

	j.workers.Go(func() {
		dec, start, err := job.run(openCtx)

		select {
		case results <- Result{Dec: dec, Err: err, gen: gen, Start: start}:
		case <-openCtx.Done():
			closeDecoded(dec)
		}
	})

	return &Opening{
		Cancel: cancel, Failures: failures, Entry: *entry, gen: gen, Chosen: 0, Target: 0, Seek: false,
	}
}

// Answer sends the seek's result to whoever waits for it.
//
// Parameters:
//   - err: the result.
func (r *Reopen) Answer(err error) {
	if r.Reply != nil {
		r.Reply <- err
	}
}
