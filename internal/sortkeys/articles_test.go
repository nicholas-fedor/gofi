// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sortkeys

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// errRekey is the failure of a store that cannot key its names again.
var errRekey = errors.New("rekey failed")

// fakeStore records the articles each new keying was asked for.
type fakeStore struct {
	// err is what each new keying returns.
	err error
	// keyed are the articles of each new keying, in order.
	keyed []catalog.Articles
	// mu guards keyed.
	mu sync.Mutex
}

// Rekey records the articles.
//
// Parameters:
//   - ctx: unused.
//   - articles: the articles.
//
// Returns:
//   - int: 0.
//   - error: err.
func (f *fakeStore) Rekey(_ context.Context, articles catalog.Articles) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.keyed = append(f.keyed, articles)

	return 0, f.err
}

// calls returns the articles of each new keying so far.
//
// Returns:
//   - []catalog.Articles: the articles, in order.
func (f *fakeStore) calls() []catalog.Articles {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]catalog.Articles(nil), f.keyed...)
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

	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, st.Close()) })

	return settings.New(st, settings.Builtin())
}

// TestRun covers following the setting. The default list applies until the run reads it, and then
// each value the setting takes. Every store is keyed again under each one. A store that fails is
// logged and the others are still keyed.
func TestRun(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		cfg := newSettings(t)
		failing, kept := &fakeStore{err: errRekey}, &fakeStore{err: nil}
		log := zerolog.Nop()
		articles := New(cfg, &log, failing, kept)

		assert.Equal(t, catalog.DefaultArticles(), articles.Current())

		ctx, stop := context.WithCancel(t.Context())

		var wg sync.WaitGroup

		wg.Go(func() { articles.Run(ctx) })
		synctest.Wait()

		_, err := cfg.Set(t.Context(), settings.LibraryArticlesKey, []string{"The A An"})
		require.NoError(t, err)
		synctest.Wait()
		assert.Equal(t, catalog.Articles{"The", "A", "An"}, articles.Current())

		_, err = cfg.Set(t.Context(), settings.LibraryArticlesKey, []string{""})
		require.NoError(t, err)
		synctest.Wait()
		assert.Empty(t, articles.Current())

		stop()
		wg.Wait()

		want := []catalog.Articles{catalog.DefaultArticles(), {"The", "A", "An"}, {}}
		assert.Equal(t, want, kept.calls())
		assert.Equal(t, want, failing.calls(), "a failed store is keyed again next time")
	})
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
