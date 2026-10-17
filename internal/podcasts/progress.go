// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"slices"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Subscriber streams playback snapshots.
type Subscriber interface {
	// Subscribe delivers the latest snapshot until ctx is canceled, then closes the channel.
	Subscribe(ctx context.Context) (<-chan playback.State, error)
}

// progress follows the episode being heard and records how far it played. It keeps only what it
// needs to save, never a copy of the playback state.
type progress struct {
	// savedAt is when the position was last saved.
	savedAt time.Time
	// db is the database.
	db *store.Store
	// log receives the failed saves.
	log *zerolog.Logger
	// episode is the ID of the episode being followed, or 0.
	episode int64
	// entry is the ID of its queue entry.
	entry uint64
	// position is how far it has played.
	position time.Duration
	// duration is its length, or 0 when unknown.
	duration time.Duration
	// saved is the position last saved, or -1 before the first save.
	saved time.Duration
	// interval is the least time between saves while it plays.
	interval time.Duration
	// finished reports that it was marked finished.
	finished bool
}

// Following an episode.
const (
	// ProgressInterval is how often the position of an episode that plays is saved.
	ProgressInterval = 10 * time.Second
	// finishMargin is how near its end an episode counts as finished, so its credits and
	// trailers need not play.
	finishMargin = 30 * time.Second
	// finishShare caps the margin of a short episode at this share of its length, as in one in
	// ten.
	finishShare = 10
	// moveTolerance is the least move of the position worth saving.
	moveTolerance = time.Second
	// finalTimeout bounds the save made once the subscription closes.
	finalTimeout = 2 * time.Second
)

// The playback controller streams the snapshots.
var _ Subscriber = (*playback.Controller)(nil)

// FollowProgress records how far each episode plays until ctx ends, so it resumes there: every
// [ProgressInterval] while it plays, at once when it pauses, and when playback leaves it. An
// episode heard to within 30 seconds of its end, or a tenth of a short one, or one the queue ran
// out after, is marked finished and starts over next time. Other items are left alone. A failed
// save is logged and the next one tries again.
//
// Parameters:
//   - ctx: the lifetime of the follower.
//   - sub: the playback controller.
//   - db: the database.
//   - log: receives the failures.
func FollowProgress(ctx context.Context, sub Subscriber, db *store.Store, log *zerolog.Logger) {
	states, err := sub.Subscribe(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Warn().Err(err).Msg("could not follow the episodes' progress")
		}

		return
	}

	follow := progress{
		savedAt: time.Time{}, db: db, log: log, episode: 0, entry: 0, position: 0, duration: 0, saved: -1,
		interval: ProgressInterval, finished: false,
	}

	var (
		last playback.State
		have bool
	)

	for state := range states {
		// After cancellation, the final save takes in the latest state.
		if ctx.Err() != nil {
			last, have = state, true

			continue
		}

		follow.observe(ctx, &state)
	}

	// The subscription closes when ctx ends, so the last save needs a deadline of its own.
	final, cancel := context.WithTimeout(context.WithoutCancel(ctx), finalTimeout)
	defer cancel()

	if have {
		follow.observe(final, &last)
	}

	follow.leave(final)
}

// finish marks the episode followed as finished, once.
//
// Parameters:
//   - ctx: bounds the write.
func (p *progress) finish(ctx context.Context) {
	if p.finished {
		return
	}

	err := MarkFinished(ctx, p.db, p.episode)
	if err != nil {
		p.log.Warn().Err(err).Msg("could not mark an episode finished")

		return
	}

	p.finished, p.saved, p.savedAt = true, 0, time.Now()
}

// leave saves where the episode followed stopped, or marks it finished, and stops following it.
//
// Parameters:
//   - ctx: bounds the write.
func (p *progress) leave(ctx context.Context) {
	if p.episode == 0 {
		return
	}

	if p.nearEnd() {
		p.finish(ctx)
	} else {
		p.save(ctx)
	}

	p.episode, p.entry = 0, 0
}

// nearEnd reports whether the episode followed has played to near its end.
//
// Returns:
//   - bool: whether it counts as finished.
func (p *progress) nearEnd() bool {
	if p.duration <= 0 {
		return false
	}

	return p.position >= p.duration-min(finishMargin, p.duration/finishShare)
}

// observe takes in a snapshot: it leaves the episode followed when another entry plays or
// playback stops, and follows the current entry when it is an episode. An episode still opening
// is followed once it opens, so a slow open saves nothing over where it stopped, and an episode
// that opens again keeps the position heard before it did.
//
// Parameters:
//   - ctx: bounds the saves.
//   - state: the snapshot.
func (p *progress) observe(ctx context.Context, state *playback.State) {
	// An episode the queue ran out after played to its end, whatever length it was given.
	if p.ranOut(state) {
		p.finish(ctx)

		p.episode, p.entry = 0, 0
	}

	id, item, playing := currentEpisode(state)

	// A stop resets the position, so the one heard before it stands.
	if p.episode != 0 && (id == 0 || state.Current != p.entry) {
		p.leave(ctx)
	}

	if id == 0 {
		return
	}

	p.track(id, state, item)

	switch {
	case p.nearEnd():
		p.finish(ctx)
	case !playing || time.Since(p.savedAt) >= p.interval:
		p.save(ctx)
	default:
	}
}

// ranOut reports whether playback ran out of queue after the episode followed played to its end:
// it stopped with no entry current and no failure, while the episode's entry is still queued.
// Removing the entry, and a stop, which keeps the entry current, are not that.
//
// Parameters:
//   - state: the snapshot.
//
// Returns:
//   - bool: whether the episode played to its end.
func (p *progress) ranOut(state *playback.State) bool {
	if p.episode == 0 || state.Current != 0 || state.Status != playback.StatusStopped || state.Err != nil {
		return false
	}

	return slices.ContainsFunc(state.Queue, func(entry playback.Entry) bool { return entry.ID == p.entry })
}

// save records the position of the episode followed, unless it has not moved since the last
// save.
//
// Parameters:
//   - ctx: bounds the write.
func (p *progress) save(ctx context.Context) {
	moved := p.position - p.saved
	if p.saved >= 0 && moved < moveTolerance && moved > -moveTolerance {
		return
	}

	err := SetPosition(ctx, p.db, p.episode, p.position)
	if err != nil {
		p.log.Warn().Err(err).Msg("could not save how far an episode played")

		return
	}

	p.saved, p.savedAt, p.finished = p.position, time.Now(), false
}

// track follows the episode a snapshot plays: it starts following one it was not, and takes in
// its position and length, the item's length when the stream does not say.
//
// Parameters:
//   - id: the episode's ID.
//   - state: the snapshot.
//   - item: the current entry's item.
func (p *progress) track(id int64, state *playback.State, item *playback.Item) {
	if p.episode == 0 {
		p.episode, p.entry, p.saved, p.savedAt, p.finished = id, state.Current, -1, time.Now(), false
	}

	p.position, p.duration = state.Position, state.Duration
	if p.duration <= 0 {
		p.duration = item.Duration
	}
}

// currentEpisode returns the episode a snapshot's current entry plays, unless playback stopped
// or the entry still opens, so nothing of it has been heard.
//
// Parameters:
//   - state: the snapshot.
//
// Returns:
//   - int64: the episode's ID, or 0 when the current entry is no episode, playback stopped or
//     the entry still opens.
//   - *playback.Item: the entry's item, or nil.
//   - bool: whether the episode plays, rather than being paused.
func currentEpisode(state *playback.State) (int64, *playback.Item, bool) {
	idx := state.Index()
	if idx < 0 || state.Status == playback.StatusStopped || state.Loading {
		return 0, nil, false
	}

	item := &state.Queue[idx].Item
	if item.Source != sources.PodcastKey {
		return 0, nil, false
	}

	id, err := ParseRef(item.Ref)
	if err != nil {
		return 0, nil, false
	}

	return id, item, state.Status == playback.StatusPlaying
}
