// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// everything is a check that finds every favorite available, so a test of the listing does not
// depend on the disk.
type everything struct{}

// testNow is the time the tests' library tells.
var testNow = time.Date(2026, time.October, 13, 9, 0, 0, 0, time.UTC)

// Check marks every favorite available.
//
// Parameters:
//   - favs: the favorites.
//
// Returns:
//   - []availability.Availability: [availability.Available] for each.
//   - error: always nil.
func (everything) Check(_ context.Context, favs []Favorite) ([]availability.Availability, error) {
	return make([]availability.Availability, len(favs)), nil
}

// newStore opens a fresh database, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func newStore(t *testing.T) *store.Store {
	t.Helper()

	db := storetest.Open(t)

	return db
}

// testLibrary returns a library of a fresh database whose clock ticks a second at each change
// and whose check finds every favorite available.
//
// Parameters:
//   - t: the test.
//   - saved: reads the queue whose current item a target names.
//
// Returns:
//   - *Library: the library.
func testLibrary(t *testing.T, saved func(ctx context.Context) (queue.Saved, error)) *Library {
	t.Helper()

	lib := NewLibrary(newStore(t), saved, everything{})

	ticks := 0
	lib.now = func() time.Time {
		ticks++

		return testNow.Add(time.Duration(ticks) * time.Second)
	}

	return lib
}

// song returns a local track's queue item.
//
// Parameters:
//   - title: the track's title, which its file is named after.
//
// Returns:
//   - queue.Item: the item.
func song(title string) queue.Item {
	return queue.Item{
		Source: "local", Ref: "/music/" + title + ".flac", Title: title, Artist: "Massive Attack",
		Album: "Mezzanine", AlbumRef: "Massive Attack\x1fMezzanine", Year: 1998, Duration: 6 * time.Minute,
	}
}

// added adds a favorite of an item of a kind to lib, failing the test on error.
//
// Parameters:
//   - t: the test.
//   - lib: the library.
//   - item: the item.
//   - kind: what of it to mark.
//
// Returns:
//   - Favorite: the favorite.
func added(t *testing.T, lib *Library, item queue.Item, kind Kind) Favorite {
	t.Helper()

	fav, err := fromItem(&item, kind)
	require.NoError(t, err)

	fresh, err := lib.add(t.Context(), &fav)
	require.NoError(t, err)
	require.True(t, fresh)

	return fav
}
