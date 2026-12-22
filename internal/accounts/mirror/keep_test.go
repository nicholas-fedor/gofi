// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"context"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
)

// second is the key of another server the keeper's tests list.
const second = "jellyfin:2"

// told records the sources a keeper said changed.
type told struct {
	// keys are the sources, in the order the keeper told of them.
	keys []string
	// mu guards keys.
	mu sync.Mutex
}

// changed records a source the keeper said changed.
//
// Parameters:
//   - key: the source's key.
func (c *told) changed(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.keys = append(c.keys, key)
}

// take returns the sources recorded since the last call.
//
// Returns:
//   - []string: the keys, in the order the keeper told of them.
func (c *told) take() []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	keys := c.keys
	c.keys = nil

	return keys
}

// connOf returns the listed connection of a server the mirror copies.
//
// Parameters:
//   - key: the source's key.
//   - lib: the server, or nil for a source the mirror does not copy.
//
// Returns:
//   - *source.Connection: the connection.
func connOf(key string, lib *library) *source.Connection {
	conn := &source.Connection{Key: key, Name: key}
	if lib != nil {
		conn.Mirror = lib
	}

	return conn
}

// running starts a keeper over an empty mirror and the sources a registry lists.
//
// Parameters:
//   - t: the test, whose end stops the keeper.
//   - registry: lists the sources.
//
// Returns:
//   - *Keeper: the running keeper.
//   - *Store: the mirror.
//   - *told: records the sources the keeper says changed.
func running(t *testing.T, registry *source.Registry) (*Keeper, *Store, *told) {
	t.Helper()

	s, _ := newStore(t)
	log := zerolog.Nop()
	keeper, heard := NewKeeper(s, &log), &told{keys: nil, mu: sync.Mutex{}}

	ctx, stop := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { keeper.Run(ctx, registry, heard.changed) })
	t.Cleanup(func() {
		stop()
		wg.Wait()
	})

	return keeper, s, heard
}

// TestKeeperRun covers what brings a server's copies up to date while gofi runs:
//   - each listed server is copied as the keeper starts, and one added later as it is listed.
//   - every 15 minutes each server is asked whether its library changed.
//   - a source asked for is copied again whatever its server says.
func TestKeeperRun(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		registry := source.NewRegistry()
		lib := newLibrary(3, "scan-1")

		registry.Put(connOf(source.LocalKey, nil))
		registry.Put(connOf(server, lib))

		keeper, s, heard := running(t, registry)

		synctest.Wait()
		assert.Equal(t, []string{server}, heard.take())
		assert.Equal(t, [3]int{1, 1, 1}, lib.asked())

		other := newLibrary(1, "added-1")

		registry.Put(connOf(second, other))
		synctest.Wait()
		assert.Equal(t, []string{second}, heard.take(), "a server added later is copied as it is listed")
		assert.Equal(t, [3]int{1, 1, 1}, lib.asked(), "the server listed before is not asked again")

		time.Sleep(interval)
		synctest.Wait()
		assert.Empty(t, heard.take(), "libraries that are as they were change nothing")
		assert.Equal(t, [3]int{2, 1, 1}, lib.asked())
		assert.Equal(t, [3]int{2, 1, 1}, other.asked())

		lib.set(func(l *library) {
			l.marker = "scan-2"
			l.albums = l.albums[1:]
		})

		time.Sleep(interval)
		synctest.Wait()
		assert.Equal(t, []string{server}, heard.take())

		keeper.Resync(second)
		keeper.Resync(second)
		keeper.Resync("subsonic:gone")
		synctest.Wait()
		assert.Equal(t, []string{second}, heard.take())
		assert.Equal(t, [3]int{4, 2, 2}, other.asked(), "a source asked for is copied again, once")

		_, err := s.State(t.Context(), server, Albums)
		require.NoError(t, err)
	})
}

// TestKeeperBusyAndFailing covers the servers that cannot be copied. One that scans its library is
// asked again a minute later, even when it was to be copied whatever it says. One that fails waits
// for the next check of every server.
func TestKeeperBusyAndFailing(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		registry := source.NewRegistry()
		busy, down := newLibrary(1, "scan-1"), newLibrary(1, "scan-1")
		busy.markerErr, down.markerErr = source.ErrLibraryBusy, errDown

		registry.Put(connOf(server, busy))
		registry.Put(connOf(second, down))

		keeper, _, heard := running(t, registry)

		synctest.Wait()
		assert.Empty(t, heard.take())
		assert.Equal(t, [3]int{1, 0, 0}, busy.asked())
		assert.Equal(t, [3]int{1, 0, 0}, down.asked())

		time.Sleep(busyRetry)
		synctest.Wait()
		assert.Equal(t, [3]int{2, 0, 0}, busy.asked(), "a scanning server is asked again a minute later")
		assert.Equal(t, [3]int{1, 0, 0}, down.asked(), "a failing server waits for the next check")

		busy.set(func(l *library) { l.markerErr = nil })
		time.Sleep(busyRetry)
		synctest.Wait()
		assert.Equal(t, []string{server}, heard.take())

		busy.set(func(l *library) { l.markerErr = source.ErrLibraryBusy })
		keeper.Resync(server)
		synctest.Wait()
		busy.set(func(l *library) { l.markerErr = nil })
		time.Sleep(busyRetry)
		synctest.Wait()
		assert.Equal(t, []string{server}, heard.take(), "the copy asked for is made once the scan ends")
		assert.Equal(t, [3]int{5, 2, 2}, busy.asked())

		down.set(func(l *library) { l.markerErr = nil })
		time.Sleep(interval)
		synctest.Wait()
		assert.Equal(t, []string{second}, heard.take())
	})
}

// TestKeeperDeletes covers the copies the keeper deletes:
//   - those of the sources gofi does not list as it starts.
//   - those of a source that is removed.
//   - those of a source that is built again after an edit, which are then made anew.
//
// The copies of a listed source whose server could not be built stay.
func TestKeeperDeletes(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		registry := source.NewRegistry()
		lib := newLibrary(1, "scan-1")

		registry.Put(connOf(server, lib))
		registry.Put(connOf(second, nil))

		s, _ := newStore(t)
		log := zerolog.Nop()
		keeper, heard := NewKeeper(s, &log), &told{keys: nil, mu: sync.Mutex{}}

		for _, key := range []string{second, "plex:9"} {
			copied(t, s, key, albumsOf(1), nil)
		}

		ctx, stop := context.WithCancel(t.Context())

		var wg sync.WaitGroup

		wg.Go(func() { keeper.Run(ctx, registry, heard.changed) })

		defer wg.Wait()
		defer stop()

		synctest.Wait()

		_, err := s.State(t.Context(), "plex:9", Albums)
		require.ErrorIs(t, err, ErrNoCopy, "the copies of a source gofi does not list are deleted")

		_, err = s.State(t.Context(), second, Albums)
		require.NoError(t, err, "the copies of a listed source without a server stay")

		before, err := s.State(t.Context(), server, Albums)
		require.NoError(t, err)

		moved := newLibrary(2, "elsewhere-1")

		registry.Put(connOf(server, moved))
		synctest.Wait()

		after, err := s.State(t.Context(), server, Albums)
		require.NoError(t, err)
		assert.NotEqual(t, before.Marker, after.Marker)
		assert.Equal(t, [3]int{1, 1, 1}, moved.asked(), "an edited source is copied from the server it names now")

		page, err := s.Catalog(server).Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 1, Sort: catalog.SortName})
		require.NoError(t, err)
		assert.Equal(t, 8, page.Total)

		registry.Remove(server)
		registry.Remove(second)
		synctest.Wait()

		for _, key := range []string{server, second} {
			_, err = s.State(t.Context(), key, Albums)
			require.ErrorIs(t, err, ErrNoCopy, "the copies of a removed source are deleted")
		}
	})
}

// syncs records the servers whose favorites a keeper synced.
type syncs struct {
	// keys are the sources, in order.
	keys []string
	// mu guards keys.
	mu sync.Mutex
	// fail makes every sync fail.
	fail bool
}

// SyncServer records the source.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - error: always nil.
func (s *syncs) SyncServer(_ context.Context, key string, _ source.Starrer) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.keys = append(s.keys, key)

	if s.fail {
		return context.DeadlineExceeded
	}

	return nil
}

// take returns the sources synced since the last call.
//
// Returns:
//   - []string: the source keys, in the order synced.
func (s *syncs) take() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	keys := s.keys
	s.keys = nil

	return keys
}

// TestKeeperFavorites covers the favorites of the servers that keep them. They sync as the keeper
// starts and at every check, after each copy of the server's listings.
//
// A server that keeps no favorites is not synced, and a failed sync is tried again at the next
// check.
func TestKeeperFavorites(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		registry := source.NewRegistry()

		starring := connOf(server, newLibrary(1, "scan-1"))
		starring.Stars = sourcemocks.NewMockStarrer(t)
		registry.Put(starring)
		registry.Put(connOf(second, newLibrary(1, "added-1")))

		s, _ := newStore(t)
		log := zerolog.Nop()
		keeper, synced := NewKeeper(s, &log), &syncs{keys: nil, mu: sync.Mutex{}, fail: true}
		keeper.UseFavorites(synced)

		ctx, stop := context.WithCancel(t.Context())

		var wg sync.WaitGroup

		wg.Go(func() { keeper.Run(ctx, registry, func(string) {}) })

		synctest.Wait()
		assert.Equal(t, []string{server}, synced.take(), "only the server that keeps favorites")

		time.Sleep(interval)
		synctest.Wait()
		assert.Equal(t, []string{server}, synced.take(), "a failed sync is tried again at the next check")

		stop()
		wg.Wait()
	})
}
