// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// subsonicOwn returns the orders a Subsonic server itself lists in. It lists albums in the orders
// every server does, with the year either way. It lists artists by name or album count and has no
// track order.
//
// Returns:
//   - source.Sorting: the orders.
func subsonicOwn() source.Sorting {
	return source.Sorting{
		Albums:     catalog.AlbumSorts(),
		Reversible: []catalog.AlbumSort{catalog.SortYear},
		Artists:    []catalog.ArtistSort{catalog.ArtistName, catalog.ArtistAlbums},
		Tracks:     nil,
	}
}

// TestSorting covers the orders a server's source lists in as the mirror's copies come and go:
//   - without a copy, the server's own orders alone.
//   - with a copy of the albums, every album order a copy lists in beside the server's own, each
//     of the copy's either way, and every artist order.
//   - with a copy of the tracks too, every track order.
//   - the orders a server only has itself stay, which are most played and random, with random last.
func TestSorting(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	own := subsonicOwn()
	ctx := t.Context()

	orders, err := s.Sorting(ctx, source.Origin{Key: server}, &own)
	require.NoError(t, err)
	assert.Equal(t, own, orders)

	orders.Albums[0] = catalog.SortRandom
	assert.Equal(t, catalog.SortAdded, own.Albums[0], "the orders share nothing with the server's own")

	fill, err := s.Fill(ctx, source.Origin{Key: server}, Albums)
	require.NoError(t, err)
	require.NoError(t, fill.Albums(ctx, albumsOf(1)))
	require.NoError(t, fill.Done(ctx, "scan 1", "digest 1"))

	orders, err = s.Sorting(ctx, source.Origin{Key: server}, &own)
	require.NoError(t, err)
	assert.Equal(t, source.Sorting{
		Albums: []catalog.AlbumSort{
			catalog.SortAdded, catalog.SortName, catalog.SortArtist, catalog.SortYear, catalog.SortPlays,
			catalog.SortGenre, catalog.SortTracks, catalog.SortLength, catalog.SortRandom,
		},
		Reversible: []catalog.AlbumSort{
			catalog.SortAdded, catalog.SortName, catalog.SortArtist, catalog.SortYear, catalog.SortGenre,
			catalog.SortTracks, catalog.SortLength,
		},
		Artists: catalog.ArtistSorts(),
		Tracks:  nil,
	}, orders)

	fill, err = s.Fill(ctx, source.Origin{Key: server}, Tracks)
	require.NoError(t, err)
	require.NoError(t, fill.Tracks(ctx, datedOf(tracksOf(albumsOf(1)))))
	require.NoError(t, fill.Done(ctx, "scan 1", "digest 1"))

	orders, err = s.Sorting(ctx, source.Origin{Key: server}, &own)
	require.NoError(t, err)
	assert.Equal(t, catalog.TrackSorts(), orders.Tracks)

	plex := source.Sorting{
		Albums: catalog.AlbumSorts(),
		Reversible: []catalog.AlbumSort{
			catalog.SortAdded, catalog.SortName, catalog.SortArtist, catalog.SortYear, catalog.SortPlays,
		},
		Artists: []catalog.ArtistSort{catalog.ArtistName, catalog.ArtistAdded},
		Tracks:  catalog.TrackSorts(),
	}

	orders, err = s.Sorting(ctx, source.Origin{Key: server}, &plex)
	require.NoError(t, err)
	assert.Equal(t, []catalog.AlbumSort{
		catalog.SortAdded, catalog.SortName, catalog.SortArtist, catalog.SortYear, catalog.SortPlays,
		catalog.SortGenre, catalog.SortTracks, catalog.SortLength,
	}, orders.Reversible, "a server's own most played order still runs both ways")
}

// TestSortingFailure covers a mirror that cannot be read, whose orders are then not known.
func TestSortingFailure(t *testing.T) {
	t.Parallel()

	s, db := newStore(t)
	own := subsonicOwn()

	require.NoError(t, db.Close())

	_, err := s.Sorting(t.Context(), source.Origin{Key: server}, &own)
	require.Error(t, err)
}

// TestWithCopied covers a server that lists no random order, whose own orders the ones a copy adds
// follow.
func TestWithCopied(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []catalog.AlbumSort{
		catalog.SortAdded, catalog.SortName, catalog.SortArtist, catalog.SortYear, catalog.SortGenre,
		catalog.SortTracks, catalog.SortLength,
	}, withCopied([]catalog.AlbumSort{catalog.SortAdded}))
}

// TestKeeperOffers covers the orders the keeper tells the registry a server's source lists in:
//   - the server's own while the mirror has no copy.
//   - every order a copy lists in once the first copy is whole.
//   - the server's own again for a source edited to another server, whose copies are deleted.
func TestKeeperOffers(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		registry := source.NewRegistry()
		lib := newLibrary(1, "scan-1")
		own := subsonicOwn()

		// The server fails its first answers, so no copy is made yet.
		lib.set(func(l *library) { l.markerErr = errDown })

		conn := connOf(server, lib)
		conn.Sorts, conn.Reversible, conn.ArtistSorts = own.Albums, own.Reversible, own.Artists
		registry.Put(conn)

		_, _, heard := running(t, registry)

		synctest.Wait()
		assert.Empty(t, heard.take())
		assert.Equal(t, own, sortingOf(t, registry, server), "the server's own orders until a copy is whole")

		lib.set(func(l *library) { l.markerErr = nil })
		time.Sleep(interval)
		synctest.Wait()
		assert.Equal(t, []string{server}, heard.take())

		offered := sortingOf(t, registry, server)
		assert.Contains(t, offered.Albums, catalog.SortGenre)
		assert.Equal(t, catalog.TrackSorts(), offered.Tracks)
		assert.Equal(t, catalog.ArtistSorts(), offered.Artists)

		// Edited, the source may point at another server. Its copies go, and its own orders are
		// back.
		lib.set(func(l *library) { l.markerErr = errDown })

		conn.Revision = 1
		registry.Put(conn)
		synctest.Wait()
		assert.Equal(t, own, sortingOf(t, registry, server))
	})
}

// sortingOf returns the orders the registry lists a source with.
//
// Parameters:
//   - t: the test.
//   - registry: lists the source.
//   - key: the source's key.
//
// Returns:
//   - source.Sorting: the orders.
func sortingOf(t *testing.T, registry *source.Registry, key string) source.Sorting {
	t.Helper()

	for _, conn := range registry.All() {
		if conn.Key == key {
			return conn.Sorting()
		}
	}

	require.Fail(t, "the registry does not list the source", key)

	return source.Sorting{}
}
