// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/rs/zerolog"
	"golang.org/x/sync/errgroup"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// SettingReader reads the refresh interval and signals when settings change.
type SettingReader interface {
	// Int returns an integer setting's value.
	Int(ctx context.Context, key string) (int, error)
	// Changes returns a channel that receives a value after any of keys changes, or after any
	// setting changes when there are no keys. It is closed once ctx ends.
	Changes(ctx context.Context, keys ...string) <-chan struct{}
}

// Tally counts what adding the feeds of a subscription list did.
type Tally struct {
	// Failed are the feeds that could not be added, each failure naming its feed.
	Failed []error
	// Added is how many podcasts were added.
	Added int
	// Skipped is how many feeds were left out, because they were added already.
	Skipped int
}

// refresher refreshes the feeds while gofi runs, each once its interval has passed since its
// last refresh or the last try.
type refresher struct {
	// lib fetches and records the feeds.
	lib *Library
	// tried is when each podcast's refresh last failed, by its ID.
	tried map[int64]time.Time
}

// Refreshing feeds.
const (
	// defaultRefreshHours is the interval when the setting does not read.
	defaultRefreshHours = 6
	// fetchLimit is how many feeds are fetched at once.
	fetchLimit = 4
)

// The settings are what the refresher reads.
var _ SettingReader = (*settings.Settings)(nil)

// Import adds the feeds of a subscription list, leaving out the ones added already. Several
// feeds are fetched at once, and one that fails is counted without stopping the others.
//
// Parameters:
//   - ctx: bounds the fetches and the writes.
//   - feeds: the list's feeds, as [feed.ReadOPML] returns them.
//
// Returns:
//   - Tally: how many were added, how many left out, and the failures.
func (l *Library) Import(ctx context.Context, feeds []feed.Outline) Tally {
	var (
		tally Tally
		mu    sync.Mutex
	)

	group := errgroup.Group{}
	group.SetLimit(fetchLimit)

	for _, outline := range feeds {
		group.Go(func() error {
			_, err := l.Add(ctx, outline.URL)

			mu.Lock()
			defer mu.Unlock()

			switch {
			case err == nil:
				tally.Added++
			case errors.Is(err, ErrExists):
				tally.Skipped++
			default:
				tally.Failed = append(tally.Failed, fmt.Errorf("%s: %w", outlineName(&outline), err))
			}

			return nil
		})
	}

	_ = group.Wait() //nolint:errcheck // Each add records its own failure.

	return tally
}

// RunRefresher refreshes each podcast's feed once the hours of the podcasts.refresh_hours
// setting have passed since its last refresh, until ctx ends, reading the setting again after
// each change. A podcast refreshed longer ago, such as before gofi started, refreshes at once. A
// refresh that fails is logged and tried again after the same interval.
//
// Parameters:
//   - ctx: the lifetime of the refresher.
//   - lib: fetches and records the feeds.
//   - cfg: the settings.
//   - log: receives what each round refreshed and the failures.
func RunRefresher(ctx context.Context, lib *Library, cfg SettingReader, log *zerolog.Logger) {
	changes := cfg.Changes(ctx)
	loop := refresher{lib: lib, tried: map[int64]time.Time{}}

	for {
		interval := refreshInterval(ctx, cfg, log)

		wait, err := loop.untilDue(ctx, interval)
		if err != nil && ctx.Err() == nil {
			log.Warn().Err(err).Msg("could not list the podcasts to refresh")
		}

		timer := time.NewTimer(wait)

		select {
		case <-ctx.Done():
			timer.Stop()

			return
		case _, ok := <-changes:
			timer.Stop()

			if !ok {
				return
			}
		case <-timer.C:
			loop.round(ctx, interval, log)
		}
	}
}

// refreshAll refreshes podcasts, several at once.
//
// Parameters:
//   - ctx: bounds the fetches and the writes.
//   - podcasts: the podcasts.
//
// Returns:
//   - []Refreshed: what each refresh did, in the order of podcasts.
func (l *Library) refreshAll(ctx context.Context, podcasts []Podcast) []Refreshed {
	results := make([]Refreshed, 0, len(podcasts))[:len(podcasts)]

	group := errgroup.Group{}
	group.SetLimit(fetchLimit)

	for i := range podcasts {
		group.Go(func() error {
			results[i] = l.refreshOne(ctx, &podcasts[i])

			return nil
		})
	}

	_ = group.Wait() //nolint:errcheck // Each refresh records its own failure.

	return results
}

// refreshOne fetches one podcast's feed and records what changed. A private feed's rows keep no
// address from it, and the library keeps where its audio and cover art are in memory.
//
// Parameters:
//   - ctx: bounds the fetch and the write.
//   - podcast: the podcast.
//
// Returns:
//   - Refreshed: what the refresh did.
func (l *Library) refreshOne(ctx context.Context, podcast *Podcast) Refreshed {
	result := Refreshed{Err: nil, Podcast: *podcast, New: 0, Changed: false}

	known := feed.Validators{ETag: podcast.ETag, LastModified: podcast.LastModified}

	src, err := l.sourceOf(ctx, podcast)
	if err != nil {
		result.Err = err

		return result
	}

	got, err := feed.Fetch(ctx, src.client, src.address, known, src.redact)
	if err != nil {
		result.Err = err

		return result
	}

	var found *places

	if got.Feed != nil && podcast.Private {
		got.Feed, found = strip(got.Feed)
	}

	err = l.db.Write(ctx, func(tx *sql.Tx) error {
		if got.Feed == nil {
			_, execErr := tx.ExecContext(ctx, `UPDATE podcasts SET refreshed = ? WHERE id = ?`, l.now().Unix(),
				podcast.ID)
			if execErr != nil {
				return fmt.Errorf("update: %w", execErr)
			}

			return nil
		}

		added, saveErr := l.save(ctx, tx, podcast.ID, got.Feed, got.Validators, Shown(podcast.FeedURL))

		result.New, result.Changed = added, true

		return saveErr
	})
	if err != nil {
		result.Err = fmt.Errorf("save podcast: %w", err)

		return result
	}

	if found != nil {
		l.places.remember(podcast.ID, found)
	}

	updated, err := Get(ctx, l.db, podcast.ID)
	if err == nil {
		result.Podcast = updated
	}

	return result
}

// next returns when a podcast is due to refresh: an interval after its last refresh, or after
// its last failed try when that came later.
//
// Parameters:
//   - podcast: the podcast.
//   - interval: the time between refreshes.
//
// Returns:
//   - [time.Time]: when it is due.
func (r *refresher) next(podcast *Podcast, interval time.Duration) time.Time {
	last := podcast.Refreshed
	if tried := r.tried[podcast.ID]; tried.After(last) {
		last = tried
	}

	return last.Add(interval)
}

// round refreshes the podcasts that are due and logs what it did.
//
// Parameters:
//   - ctx: bounds the refreshes.
//   - interval: the time between refreshes of a podcast.
//   - log: receives the results.
func (r *refresher) round(ctx context.Context, interval time.Duration, log *zerolog.Logger) {
	all, err := List(ctx, r.lib.db)
	if err != nil {
		log.Warn().Err(err).Msg("could not list the podcasts to refresh")

		return
	}

	now := r.lib.now()
	due := slices.DeleteFunc(all, func(podcast Podcast) bool { return r.next(&podcast, interval).After(now) })

	added := 0

	for _, result := range r.lib.refreshAll(ctx, due) {
		if result.Err != nil {
			r.tried[result.Podcast.ID] = now

			log.Warn().Err(result.Err).Str("podcast", result.Podcast.Title).Msg("could not refresh a podcast")

			continue
		}

		delete(r.tried, result.Podcast.ID)

		added += result.New
	}

	if len(due) > 0 {
		log.Info().Int("podcasts", len(due)).Int("new", added).Msg("refreshed the podcasts")
	}
}

// untilDue returns how long until the next podcast is due to refresh.
//
// Parameters:
//   - ctx: bounds the query.
//   - interval: the time between refreshes of a podcast.
//
// Returns:
//   - [time.Duration]: the wait, 0 when one is due now, or interval when there are no podcasts.
//   - error: the query failure, with interval as the wait.
func (r *refresher) untilDue(ctx context.Context, interval time.Duration) (time.Duration, error) {
	all, err := List(ctx, r.lib.db)
	if err != nil {
		return interval, err
	}

	wait := interval
	now := r.lib.now()

	for i := range all {
		wait = min(wait, max(r.next(&all[i], interval).Sub(now), 0))
	}

	return wait, nil
}

// refreshInterval reads the time between refreshes of a podcast, falling back to the default
// when the setting does not read.
//
// Parameters:
//   - ctx: bounds the read.
//   - cfg: the settings.
//   - log: receives a failed read.
//
// Returns:
//   - [time.Duration]: the interval.
func refreshInterval(ctx context.Context, cfg SettingReader, log *zerolog.Logger) time.Duration {
	hours, err := cfg.Int(ctx, settings.PodcastRefreshKey)
	if err != nil || hours < 1 {
		if ctx.Err() == nil {
			log.Warn().Err(err).Msg("could not read podcasts.refresh_hours, so the default applies")
		}

		hours = defaultRefreshHours
	}

	return time.Duration(hours) * time.Hour
}

// outlineName names a feed of a subscription list in a failure: its title, else its redacted
// address.
//
// Parameters:
//   - outline: the feed.
//
// Returns:
//   - string: the name.
func outlineName(outline *feed.Outline) string {
	if outline.Title != "" {
		return outline.Title
	}

	return httpx.RedactURL(outline.URL)
}
