// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sortkeys

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// Store keeps keys of names, which it can key again under other articles.
type Store interface {
	// Rekey keys every name again under articles, and returns how many rows changed.
	Rekey(ctx context.Context, articles catalog.Articles) (int, error)
}

// Articles holds the articles in force and keys the stores again when they change.
type Articles struct {
	// cfg holds the setting.
	cfg settings.Watcher
	// log receives the failures of a read or a new keying.
	log *zerolog.Logger
	// current is the articles in force.
	current atomic.Pointer[catalog.Articles]
	// stores keep keys under the articles in force.
	stores []Store
}

// The waits before a store that failed is keyed again.
const (
	// firstRetry is the wait after the first failure.
	firstRetry = 5 * time.Second
	// retryLimit is the longest wait.
	retryLimit = 5 * time.Minute
	// retryFactor is how much longer each wait is than the one before.
	retryFactor = 2
)

// New returns the articles in force, which are the default list until [Articles.Load] or
// [Articles.Run] reads the setting.
//
// Parameters:
//   - cfg: the settings.
//   - log: receives the failures.
//   - stores: the stores to key again when the articles change.
//
// Returns:
//   - *Articles: the articles.
func New(cfg settings.Watcher, log *zerolog.Logger, stores ...Store) *Articles {
	articles := &Articles{cfg: cfg, log: log, current: atomic.Pointer[catalog.Articles]{}, stores: stores}

	articles.current.Store(new(catalog.DefaultArticles()))

	return articles
}

// Current returns the articles in force, and is safe for concurrent use.
//
// Returns:
//   - catalog.Articles: the articles.
func (a *Articles) Current() catalog.Articles {
	return *a.current.Load()
}

// Load reads the setting once, for a command that runs without the player.
//
// Parameters:
//   - ctx: bounds the read.
//
// Returns:
//   - error: the read failure, which leaves the articles as they were.
func (a *Articles) Load(ctx context.Context) error {
	text, err := settings.Get(ctx, a.cfg, settings.LibraryArticles)
	if err != nil {
		return fmt.Errorf("read %s: %w", settings.LibraryArticles.Name(), err)
	}

	a.current.Store(new(catalog.ParseArticles(text)))

	return nil
}

// Run follows the setting until ctx ends.
//
// It reads the setting as it starts and after each change, and keys each store again under what it
// reads. A store keyed under the same articles before changes nothing. The start then costs one
// read of each store.
//
// A store that fails is keyed again after 5 seconds. The wait doubles with each further failure, up
// to 5 minutes, and a change of the setting starts over.
//
// Parameters:
//   - ctx: ends the run.
func (a *Articles) Run(ctx context.Context) {
	var (
		behind []Store
		wait   time.Duration
		retry  <-chan time.Time
	)

	readings := settings.Watch(ctx, a.cfg, settings.LibraryArticles)

	for {
		select {
		case reading, ok := <-readings:
			if !ok {
				return
			}

			if reading.Err != nil {
				a.log.Warn().Err(reading.Err).Msg("could not read the sort articles")

				continue
			}

			a.current.Store(new(catalog.ParseArticles(reading.Value)))

			behind, wait = a.stores, firstRetry
		case <-retry:
			wait = min(wait*retryFactor, retryLimit)
		}

		behind, retry = a.rekey(ctx, behind), nil
		if len(behind) > 0 {
			retry = time.After(wait)
		}
	}
}

// rekey keys stores again under the articles in force, and logs each failure.
//
// Parameters:
//   - ctx: bounds the writes.
//   - stores: the stores to key.
//
// Returns:
//   - []Store: the stores that failed, which keep the keys they had.
func (a *Articles) rekey(ctx context.Context, stores []Store) []Store {
	var failed []Store

	for _, store := range stores {
		_, err := store.Rekey(ctx, a.Current())
		if err == nil {
			continue
		}

		failed = append(failed, store)

		if ctx.Err() == nil {
			a.log.Warn().Err(err).Msg("could not sort names under the new articles")
		}
	}

	return failed
}
