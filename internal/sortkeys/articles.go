// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sortkeys

import (
	"context"
	"fmt"
	"sync/atomic"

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
// Parameters:
//   - ctx: ends the run.
func (a *Articles) Run(ctx context.Context) {
	for reading := range settings.Watch(ctx, a.cfg, settings.LibraryArticles) {
		if reading.Err != nil {
			a.log.Warn().Err(reading.Err).Msg("could not read the sort articles")

			continue
		}

		articles := catalog.ParseArticles(reading.Value)
		a.current.Store(&articles)

		for _, store := range a.stores {
			_, err := store.Rekey(ctx, articles)
			if err != nil && ctx.Err() == nil {
				a.log.Warn().Err(err).Msg("could not sort names under the new articles")
			}
		}
	}
}
