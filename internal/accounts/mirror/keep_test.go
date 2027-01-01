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

	run(t, keeper, registry, heard)

	return keeper, s, heard
}

// run runs a keeper until the test ends.
//
// Parameters:
//   - t: the test, whose end stops the keeper.
//   - keeper: the keeper.
//   - registry: lists the sources.
//   - heard: records the sources the keeper says changed.
func run(t *testing.T, keeper *Keeper, registry *source.Registry, heard *told) {
	t.Helper()

	ctx, stop := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { keeper.Run(ctx, registry, heard.changed) })
	t.Cleanup(func() {
		stop()
		wg.Wait()
	})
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

		_, err := s.State(t.Context(), source.Origin{Key: server}, Albums)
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
//   - those of a source that is edited to another server, which are then made anew.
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

		run(t, keeper, registry, heard)

		synctest.Wait()

		_, err := s.State(t.Context(), source.Origin{Key: "plex:9"}, Albums)
		require.ErrorIs(t, err, ErrNoCopy, "the copies of a source gofi does not list are deleted")

		_, err = s.State(t.Context(), source.Origin{Key: second}, Albums)
		require.NoError(t, err, "the copies of a listed source without a server stay")

		before, err := s.State(t.Context(), source.Origin{Key: server}, Albums)
		require.NoError(t, err)

		moved := newLibrary(2, "elsewhere-1")
		edited := connOf(server, moved)
		edited.Revision = 1

		registry.Put(edited)
		synctest.Wait()

		after, err := s.State(t.Context(), source.Origin{Key: server, Revision: 1}, Albums)
		require.NoError(t, err)
		assert.NotEqual(t, before.Marker, after.Marker)
		assert.Equal(t, [3]int{1, 1, 1}, moved.asked(), "an edited source is copied from the server it names now")

		page, err := s.Catalog(source.Origin{Key: server, Revision: 1}).Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 1, Sort: catalog.SortName})
		require.NoError(t, err)
		assert.Equal(t, 8, page.Total)

		registry.Remove(server)
		registry.Remove(second)
		synctest.Wait()

		for _, from := range []source.Origin{{Key: server, Revision: 1}, {Key: second}} {
			_, err = s.State(t.Context(), from, Albums)
			require.ErrorIs(t, err, ErrNoCopy, "the copies of a removed source are deleted")
		}
	})
}

// gated is a library whose album pages wait for the test.
type gated struct {
	*library

	// open releases one page for each value it gets.
	open chan struct{}
}

// Albums returns a page of the albums once the test releases it.
//
// Parameters:
//   - ctx: ends the wait.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Album]: the page.
//   - error: ctx's end, or the library's failure.
func (g *gated) Albums(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	select {
	case <-g.open:
		return g.library.Albums(ctx, query)
	case <-ctx.Done():
		return catalog.Page[catalog.Album]{}, ctx.Err()
	}
}

// TestKeeperEditDuringCopy covers a source edited to another server while the keeper copies one. The new server
// cannot be copied yet. Whether the copy under way is of another source or of the edited one as it was:
//   - the edited source lists from its new server at once, and still does once the copy is whole.
//   - it offers its new server's own orders.
//   - the favorites of the server it named before are not synced.
func TestKeeperEditDuringCopy(t *testing.T) {
	t.Parallel()

	tests := map[string]string{"another source": "jellyfin:0", "the edited source": server}

	for name, busy := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				registry := source.NewRegistry()
				s, _ := newStore(t)
				log := zerolog.Nop()
				keeper, synced := NewKeeper(s, &log), &syncs{keys: nil, mu: sync.Mutex{}, fail: false}
				keeper.UseFavorites(synced)

				if busy != server {
					copied(t, s, server, albumsOf(1), nil)
				}

				before := connOf(server, newLibrary(1, "scan-1"))
				before.Stars = sourcemocks.NewMockStarrer(t)
				registry.Put(before)

				copying := connOf(busy, nil)
				held := &gated{library: newLibrary(1, "scan-1"), open: make(chan struct{})}
				copying.Mirror, copying.Stars = held, before.Stars
				registry.Put(copying)

				run(t, keeper, registry, &told{keys: nil, mu: sync.Mutex{}})

				synctest.Wait()

				down := newLibrary(1, "elsewhere-1")
				down.markerErr = errDown

				edited := keeper.Serve(&source.Connection{
					Key: server, Revision: 1, Browser: &live{asked: 0}, Mirror: down, Sorts: catalog.AlbumSorts(),
				})
				registry.Put(&edited)

				listsLive := func() {
					page, err := edited.Browser.Albums(t.Context(), catalog.AlbumQuery{Limit: 1, Sort: catalog.SortName})
					require.NoError(t, err)
					assert.Equal(t, liveTitle, page.Items[0].Title)
				}

				listsLive()

				held.open <- struct{}{}

				synctest.Wait()
				listsLive()
				assert.Equal(t, catalog.AlbumSorts(), sortingOf(t, registry, server).Albums)
				assert.NotContains(t, synced.take(), server)
			})
		})
	}
}

// TestKeeperRemovalDuringCopy covers a source removed while the keeper copies its server. The favorites of that
// server are not synced, and the copy is deleted. That is also so when a source with the same key is listed before
// the copy ends, and that source offers its own server's orders.
func TestKeeperRemovalDuringCopy(t *testing.T) {
	t.Parallel()

	for name, again := range map[string]bool{"removed": false, "listed again": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				registry := source.NewRegistry()
				s, db := newStore(t)
				log := zerolog.Nop()
				keeper, synced := NewKeeper(s, &log), &syncs{keys: nil, mu: sync.Mutex{}, fail: false}
				keeper.UseFavorites(synced)

				held := &gated{library: newLibrary(1, "scan-1"), open: make(chan struct{})}
				copying := connOf(server, nil)
				copying.Mirror, copying.Stars = held, sourcemocks.NewMockStarrer(t)
				registry.Put(copying)

				run(t, keeper, registry, &told{keys: nil, mu: sync.Mutex{}})
				synctest.Wait()

				registry.Remove(server)

				down := newLibrary(1, "elsewhere-1")
				down.markerErr = errDown

				if again {
					listed := connOf(server, down)
					listed.Revision, listed.Sorts = 1, catalog.AlbumSorts()
					registry.Put(listed)
				}

				held.open <- struct{}{}

				synctest.Wait()
				assert.Empty(t, synced.take())
				assert.Zero(t, rowsIn(t, db, "mirror_albums"))

				if again {
					assert.Equal(t, [3]int{1, 0, 0}, down.asked(), "the source listed again is asked for its library")
					assert.Equal(t, catalog.AlbumSorts(), sortingOf(t, registry, server).Albums)
				}
			})
		})
	}
}

// TestKeeperStartsAfterEdit covers a gofi that stopped right after a source was edited to another server. The
// next one deletes the copy made before the edit and lists the source from its server.
func TestKeeperStartsAfterEdit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		registry := source.NewRegistry()
		down := newLibrary(1, "elsewhere-1")
		down.markerErr = errDown

		edited := connOf(server, down)
		edited.Revision = 1
		registry.Put(edited)

		s, db := newStore(t)
		log := zerolog.Nop()
		keeper := NewKeeper(s, &log)
		copied(t, s, server, albumsOf(1), nil)

		run(t, keeper, registry, &told{keys: nil, mu: sync.Mutex{}})

		synctest.Wait()
		assert.Zero(t, rowsIn(t, db, "mirror_albums"))
	})
}

// TestKeeperKeepsAfterRename covers a source built again at the same revision, as an edit of its name alone
// does. Its copy stays, and its server is asked whether its library changed.
func TestKeeperKeepsAfterRename(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		registry := source.NewRegistry()
		lib := newLibrary(1, "scan-1")
		registry.Put(connOf(server, lib))

		_, s, heard := running(t, registry)

		synctest.Wait()
		assert.Equal(t, []string{server}, heard.take())

		registry.Put(connOf(server, lib))
		synctest.Wait()
		assert.Empty(t, heard.take())
		assert.Equal(t, [3]int{2, 1, 1}, lib.asked(), "the library is not copied again")

		_, err := s.State(t.Context(), source.Origin{Key: server}, Albums)
		require.NoError(t, err)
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

		run(t, keeper, registry, &told{keys: nil, mu: sync.Mutex{}})

		synctest.Wait()
		assert.Equal(t, []string{server}, synced.take(), "only the server that keeps favorites")

		time.Sleep(interval)
		synctest.Wait()
		assert.Equal(t, []string{server}, synced.take(), "a failed sync is tried again at the next check")
	})
}
