// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// listedAs returns a source of key and name that opens nothing, as a registry lists it.
//
// Parameters:
//   - key: the source's key.
//   - name: its name.
//
// Returns:
//   - Connection: the source, in search.
func listedAs(key, name string) Connection {
	return Connection{Open: silent{name: name}, Key: key, Name: name, InSearch: true}
}

// TestSubscribe covers following a registry:
//   - the current listing first.
//   - the listing after a put, which counts the source's builds.
//   - the listing after a rename, a change of search and a removal.
//   - a rename or search change that changes nothing, which tells nothing.
//   - a removal of a key the registry does not list, which tells nothing.
//   - the channel closing once its context ends.
func TestSubscribe(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	reg := NewRegistry()
	local := listedAs(LocalKey, "Local")

	reg.Put(&local)

	listings := reg.Subscribe(ctx)

	first := <-listings
	assert.Equal(t, []string{LocalKey}, keysOf(first.Sources))
	assert.Equal(t, map[string]uint64{LocalKey: 1}, first.Builds)

	server := listedAs("subsonic:1", "Den")
	reg.Put(&server)

	got := <-listings
	assert.Equal(t, []string{LocalKey, "subsonic:1"}, keysOf(got.Sources))
	assert.Equal(t, uint64(1), got.Builds["subsonic:1"])

	reg.Put(&server)
	assert.Equal(t, uint64(2), (<-listings).Builds["subsonic:1"], "a source built again counts again")

	reg.Rename("subsonic:1", "Attic")
	assert.Equal(t, "Attic", (<-listings).Sources[1].Name)

	reg.SetInSearch("subsonic:1", false)
	assert.False(t, (<-listings).Sources[1].InSearch)

	reg.Rename("subsonic:1", "Attic")
	reg.SetInSearch("subsonic:1", false)
	reg.Remove("nothing")

	select {
	case extra := <-listings:
		t.Fatalf("a change of nothing told %v", keysOf(extra.Sources))
	default:
	}

	reg.Remove("subsonic:1")

	gone := <-listings
	assert.Equal(t, []string{LocalKey}, keysOf(gone.Sources))
	assert.NotContains(t, gone.Builds, "subsonic:1")

	cancel()

	_, open := <-listings
	assert.False(t, open, "the channel closes once its context ends")
}

// TestSubscribeLatest covers a follower that reads after several changes, which gets only the
// latest listing. It also covers followers that change the registry from several goroutines at
// once.
func TestSubscribeLatest(t *testing.T) {
	t.Parallel()

	reg := NewRegistry()
	listings := reg.Subscribe(t.Context())

	require.Empty(t, keysOf((<-listings).Sources))

	var wg sync.WaitGroup

	for _, key := range []string{"subsonic:1", "subsonic:2", "subsonic:3"} {
		wg.Go(func() {
			conn := listedAs(key, key)
			reg.Put(&conn)
		})
	}

	wg.Wait()

	assert.Equal(t, []string{"subsonic:1", "subsonic:2", "subsonic:3"}, keysOf((<-listings).Sources), "only the latest")

	select {
	case extra := <-listings:
		t.Fatalf("a follower behind got an older listing too: %v", keysOf(extra.Sources))
	default:
	}
}
