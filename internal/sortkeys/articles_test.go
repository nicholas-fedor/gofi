// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sortkeys

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// errRekey is the failure of a store that cannot key its names again.
var errRekey = errors.New("rekey failed")

// keying is one call to key the names again.
type keying struct {
	// articles are the articles to key under.
	articles catalog.Articles
	// at is how long after the start the call came.
	at time.Duration
}

// fakeStore records each call to key the names again.
type fakeStore struct {
	// start is when the test began.
	start time.Time
	// keyed are the calls, in order.
	keyed []keying
	// failures is how many of the first calls fail.
	failures int
	// rows is how many rows each call that works changes.
	rows int
	// mu guards keyed.
	mu sync.Mutex
}

// Rekey records the call, and fails while fewer calls than the failures came before it.
//
// Parameters:
//   - articles: the articles.
//
// Returns:
//   - int: how many rows changed, which is 0 for a call that fails.
//   - error: the failure, or nil.
func (f *fakeStore) Rekey(_ context.Context, articles catalog.Articles) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.keyed = append(f.keyed, keying{articles: articles, at: time.Since(f.start)})
	if len(f.keyed) <= f.failures {
		return 0, errRekey
	}

	return f.rows, nil
}

// calls returns the calls so far.
//
// Returns:
//   - []keying: the calls, in order.
func (f *fakeStore) calls() []keying {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]keying(nil), f.keyed...)
}

// newSettings opens settings in a new store, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *settings.Settings: the settings.
func newSettings(t *testing.T) *settings.Settings {
	t.Helper()

	st := storetest.Open(t)

	return settings.New(st, settings.Builtin())
}

// startRun runs articles until ctx ends, and returns once it has tried every store under the default
// list. Call it in a synctest bubble.
//
// Parameters:
//   - ctx: ends the run.
//   - t: the test.
//   - cfg: the settings.
//   - stores: the stores to key.
//
// Returns:
//   - *Articles: the articles.
func startRun(ctx context.Context, t *testing.T, cfg *settings.Settings, stores ...Store) *Articles {
	t.Helper()

	log := zerolog.Nop()
	articles := New(cfg, &log, stores...)

	assert.Equal(t, catalog.DefaultArticles(), articles.Current())

	go articles.Run(ctx, func() {})

	synctest.Wait()

	return articles
}

// save saves the setting, and returns once the run has tried every store under it.
//
// Parameters:
//   - ctx: bounds the write.
//   - t: the test.
//   - cfg: the settings.
//   - text: the articles, apart by spaces.
func save(ctx context.Context, t *testing.T, cfg *settings.Settings, text string) {
	t.Helper()

	_, err := cfg.Set(ctx, settings.LibraryArticlesKey, []string{text})
	require.NoError(t, err)
	synctest.Wait()
}

// TestRun covers following the setting. The default list applies until the run reads it, and then
// each value the setting takes. Every store is keyed again once under each one.
func TestRun(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		first, second := &fakeStore{start: time.Now()}, &fakeStore{start: time.Now()}
		cfg := newSettings(t)
		articles := startRun(t.Context(), t, cfg, first, second)

		save(t.Context(), t, cfg, "The A An")
		assert.Equal(t, catalog.Articles{"The", "A", "An"}, articles.Current())

		save(t.Context(), t, cfg, "")
		assert.Empty(t, articles.Current())

		want := []keying{
			{articles: catalog.DefaultArticles()},
			{articles: catalog.Articles{"The", "A", "An"}},
			{articles: catalog.Articles{}},
		}
		assert.Equal(t, want, first.calls())
		assert.Equal(t, want, second.calls())
	})
}

// TestRunRetries covers a store that fails beside one that works. The failed store alone is keyed
// again after 5 seconds, and then after twice the wait before, up to 5 minutes. No store is keyed in
// the hour after the run ends.
func TestRunRetries(t *testing.T) {
	t.Parallel()

	defaults, changed := catalog.DefaultArticles(), catalog.Articles{"Der"}

	tests := []struct {
		// name names the case.
		name string
		// wantFailing and wantKept are the calls each store gets.
		wantFailing, wantKept []keying
		// failures is how many of the first calls fail.
		failures int
		// change is when the setting changes, or 0 for never.
		change time.Duration
		// stop is how long after the start or the change the run ends.
		stop time.Duration
	}{
		{
			name:     "the store works at the fourth try",
			failures: 3,
			stop:     time.Hour,
			wantFailing: []keying{
				{defaults, 0},
				{defaults, 5 * time.Second},
				{defaults, 15 * time.Second},
				{defaults, 35 * time.Second},
			},
			wantKept: []keying{{defaults, 0}},
		},
		{
			name:     "the wait grows to 5 minutes",
			failures: 1000,
			stop:     16 * time.Minute,
			wantFailing: []keying{
				{defaults, 0},
				{defaults, 5 * time.Second},
				{defaults, 15 * time.Second},
				{defaults, 35 * time.Second},
				{defaults, 75 * time.Second},
				{defaults, 155 * time.Second},
				{defaults, 315 * time.Second},
				{defaults, 615 * time.Second},
				{defaults, 915 * time.Second},
			},
			wantKept: []keying{{defaults, 0}},
		},
		{
			name:     "a change starts over under the new articles",
			failures: 4,
			change:   16 * time.Second,
			stop:     time.Hour,
			wantFailing: []keying{
				{defaults, 0},
				{defaults, 5 * time.Second},
				{defaults, 15 * time.Second},
				{changed, 16 * time.Second},
				{changed, 21 * time.Second},
			},
			wantKept: []keying{{defaults, 0}, {changed, 16 * time.Second}},
		},
		{
			name:        "the run ends during the wait",
			failures:    1,
			stop:        time.Second,
			wantFailing: []keying{{defaults, 0}},
			wantKept:    []keying{{defaults, 0}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				ctx, stop := context.WithCancel(t.Context())
				defer stop()

				failing := &fakeStore{start: time.Now(), failures: tt.failures}
				kept := &fakeStore{start: time.Now()}
				cfg := newSettings(t)
				startRun(ctx, t, cfg, failing, kept)

				if tt.change > 0 {
					synctest.Sleep(tt.change)
					save(ctx, t, cfg, "Der")
				}

				synctest.Sleep(tt.stop)
				stop()
				synctest.Sleep(time.Hour)

				assert.Equal(t, tt.wantFailing, failing.calls())
				assert.Equal(t, tt.wantKept, kept.calls())
			})
		})
	}
}

// TestRunTellsChanges covers when the run tells that the order of names changed.
func TestRunTellsChanges(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// saved is the setting before the start, or "" for the default.
		saved string
		// change is the setting after the start, or "" for no change.
		change string
		// want is when each call came.
		want []time.Duration
		// failures is how many of the store's first calls fail.
		failures int
		// rows is how many rows each call that works changes.
		rows int
		// loaded reports whether the setting is loaded before the run.
		loaded bool
	}{
		{name: "the start under the same articles"},
		{name: "the start with a store keyed under other articles", rows: 2, want: []time.Duration{0}},
		{name: "the start under other articles than the default", saved: "Der", want: []time.Duration{0}},
		{name: "the start after a load of other articles than the default", saved: "Der", loaded: true},
		{name: "a change with no row to key", change: "Der", want: []time.Duration{time.Minute}},
		{
			name:     "a store that works at the third try",
			saved:    "Der",
			failures: 2,
			rows:     2,
			want:     []time.Duration{0, 15 * time.Second},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				cfg := newSettings(t)
				if tt.saved != "" {
					save(t.Context(), t, cfg, tt.saved)
				}

				start, log := time.Now(), zerolog.Nop()
				store := &fakeStore{start: start, failures: tt.failures, rows: tt.rows}

				articles := New(cfg, &log, store)
				if tt.loaded {
					require.NoError(t, articles.Load(t.Context()))
				}

				var told []time.Duration

				go articles.Run(t.Context(), func() {
					assert.NotEmpty(t, store.calls(), "the stores are keyed first")

					told = append(told, time.Since(start))
				})

				synctest.Sleep(time.Minute)

				if tt.change != "" {
					save(t.Context(), t, cfg, tt.change)
				}

				synctest.Sleep(time.Hour)
				assert.Equal(t, tt.want, told)
			})
		})
	}
}

// TestLoad covers reading the setting once, and a failed read, which leaves the articles as they
// were.
func TestLoad(t *testing.T) {
	t.Parallel()

	cfg := newSettings(t)
	log := zerolog.Nop()
	articles := New(cfg, &log)

	_, err := cfg.Set(t.Context(), settings.LibraryArticlesKey, []string{"Der Die Das"})
	require.NoError(t, err)
	require.NoError(t, articles.Load(t.Context()))
	assert.Equal(t, catalog.Articles{"Der", "Die", "Das"}, articles.Current())

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	require.Error(t, articles.Load(canceled))
	assert.Equal(t, catalog.Articles{"Der", "Die", "Das"}, articles.Current())
}
