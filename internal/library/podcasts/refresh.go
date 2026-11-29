// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/rs/zerolog"
	"golang.org/x/sync/errgroup"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// Tally counts what adding the feeds of a subscription list did.
type Tally struct {
	// Failed are the feeds that could not be added, each failure naming its feed.
	Failed []error
	// Added is how many podcasts were added.
	Added int
	// Skipped is how many feeds were left out, because they were added already.
	Skipped int
}

// refresher refreshes the feeds while gofi runs. It refreshes each once its interval has passed
// since its last refresh or the last try.
type refresher struct {
	// lib fetches and records the feeds.
	lib *Library
	// tried is when each podcast's refresh last failed, by its ID.
	tried map[int64]time.Time
}

// feedSource is where a podcast's feed is fetched from, and how a failure shows the address.
type feedSource struct {
	// client sends the request: a [httpx.Private] client for a private feed.
	client *http.Client
	// redact hides the address in a failure. For a public feed it hides the query string and
	// user info. For a private one it hides everything but the address a private podcast's row
	// shows.
	redact func(err error) error
	// address is the feed's full address.
	address string
}

// Refreshing feeds.
const (
	// defaultRefreshHours is the interval when the setting does not read.
	defaultRefreshHours = 6
	// fetchLimit is how many feeds are fetched at once.
	fetchLimit = 4
)

// Import adds the feeds of a subscription list, leaving out the ones added already. Several
// feeds are fetched at once, and one that fails is counted without stopping the others.
//
// Parameters:
//   - ctx: bounds the fetches and the writes.
//   - feeds: the list's feeds, as [feed.ReadOPMLFile] returns them.
//
// Returns:
//   - Tally: how many were added, how many left out, and the failures.
//   - error: always nil, since each feed's failure is in the tally.
func (l *Library) Import(ctx context.Context, feeds []feed.Outline) (Tally, error) {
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

	return tally, nil
}

// RunRefresher refreshes each podcast's feed once the hours of the podcasts.refresh_hours
// setting have passed since its last refresh. It runs until ctx ends and reads the setting again
// after each change of it. A podcast refreshed longer ago, such as before gofi started,
// refreshes at once. A refresh that fails is logged and tried again after the same interval.
//
// Parameters:
//   - ctx: the lifetime of the refresher.
//   - lib: fetches and records the feeds.
//   - cfg: the settings.
//   - log: receives what each round refreshed and the failures.
func RunRefresher(ctx context.Context, lib *Library, cfg settings.Watcher, log *zerolog.Logger) {
	readings := settings.Watch(ctx, cfg, settings.PodcastRefresh)
	loop := refresher{lib: lib, tried: map[int64]time.Time{}}

	reading, ok := <-readings
	if !ok {
		return
	}

	for {
		interval := refreshInterval(ctx, reading, log)

		wait, err := loop.untilDue(ctx, interval)
		if err != nil && ctx.Err() == nil {
			log.Warn().Err(err).Msg("could not list the podcasts to refresh")
		}

		timer := time.NewTimer(wait)

		select {
		case <-ctx.Done():
			timer.Stop()

			return
		case reading, ok = <-readings:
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
// address from it. The library keeps where its audio and cover art are in memory.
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

		added, saveErr := l.save(ctx, tx, podcast.ID, got.Feed, got.Validators, private.Shown(podcast.FeedURL))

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

// sourceOf returns where a podcast's feed is fetched from. For a public feed it is the address
// its row keeps. For a private feed it is the full one from the secrets store, fetched by a
// client that passes it to no other server.
//
// Parameters:
//   - ctx: bounds opening the store and reading the address.
//   - podcast: the podcast.
//
// Returns:
//   - feedSource: the address, the client and how a failure hides the address.
//   - error: [private.ErrNoSecrets], or the store's failure.
func (l *Library) sourceOf(ctx context.Context, podcast *Podcast) (feedSource, error) {
	if !podcast.Private {
		return feedSource{client: l.client, redact: httpx.Redact, address: podcast.FeedURL}, nil
	}

	creds, err := l.secretsStore(ctx)
	if err != nil {
		return feedSource{}, err
	}

	full, err := creds.Get(ctx, private.FeedItem(podcast.ID))
	if err != nil {
		return feedSource{}, fmt.Errorf("read the feed's address: %w", err)
	}

	return feedSource{client: l.private, redact: hiding(private.Shown(podcast.FeedURL)), address: full.Reveal()}, nil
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

// refreshInterval returns the time between refreshes of a podcast that a reading of the setting
// gives. When the setting did not read or is under 1 hour, it returns the default of 6 hours.
//
// Parameters:
//   - ctx: tells whether the refresher is ending, when a failed read is not worth a warning.
//   - reading: the reading of podcasts.refresh_hours.
//   - log: receives a failed read.
//
// Returns:
//   - [time.Duration]: the interval.
func refreshInterval(ctx context.Context, reading settings.Reading[int], log *zerolog.Logger) time.Duration {
	hours := reading.Value
	if reading.Err != nil || hours < 1 {
		if ctx.Err() == nil {
			log.Warn().Err(reading.Err).Msg("could not read podcasts.refresh_hours, so the default applies")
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
