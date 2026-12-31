// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// silent is a source that opens nothing.
type silent struct {
	// name tells one silent source from another.
	name string
}

// errNoStream is the failure of a source that opens nothing.
var errNoStream = errors.New("no stream")

// Open opens nothing.
//
// Returns:
//   - *audio.Stream: nil.
//   - error: always the failure of a source that opens nothing.
func (silent) Open(context.Context, string) (*audio.Stream, error) {
	return nil, errNoStream
}

// TestRegistry covers looking a player up by its source's key. It also covers a later player
// under the same key replacing the first, and a key nothing is registered under.
func TestRegistry(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	registry.Register("local", Player{Open: silent{name: "first"}})

	player, err := registry.Lookup("local")
	require.NoError(t, err)
	assert.Equal(t, silent{name: "first"}, player.Open)
	assert.Nil(t, player.Seek, "the player cannot seek")

	registry.Register("local", Player{Open: silent{name: "second"}})

	player, err = registry.Lookup("local")
	require.NoError(t, err)
	assert.Equal(t, silent{name: "second"}, player.Open)

	_, err = registry.Lookup("nowhere")
	require.ErrorIs(t, err, errUnknownSource)
	assert.Empty(t, registry.All(), "a registered player lists nowhere")
}

// TestRegistryListed covers the listed sources:
//   - the local files first and the others by name, whatever their case.
//   - a source put again in place of the first.
//   - one that could not be built, which lists but plays nothing.
//   - a source left out of search.
//   - a source renamed keeps its player.
//   - a source removed lists and plays no more.
func TestRegistryListed(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()

	for _, conn := range []Connection{
		{Open: silent{name: "zed"}, Key: "subsonic:2", Name: "zed", InSearch: true},
		{Open: silent{name: "attic"}, Key: "subsonic:1", Name: "Attic", InSearch: true},
		{Open: silent{name: "local"}, Key: LocalKey, Name: "Local", InSearch: true},
		{Open: silent{name: "Attic"}, Key: "plex:4", Name: "attic", InSearch: true},
	} {
		registry.Put(&conn)
	}

	assert.Equal(t, []string{LocalKey, "subsonic:1", "plex:4", "subsonic:2"}, keysOf(registry.All()))

	name, ok := registry.Named("subsonic:1")
	assert.True(t, ok)
	assert.Equal(t, "Attic", name)

	_, ok = registry.Named(RadioKey)
	assert.False(t, ok, "radio plays but is not listed")

	refused := Connection{Open: silent{name: "new"}, Key: "subsonic:2", Name: "Zed", Err: ErrSignIn}
	registry.Put(&refused)

	_, err := registry.Lookup("subsonic:2")
	require.ErrorIs(t, err, errUnknownSource, "a source that could not be built plays nothing")
	assert.Len(t, registry.All(), 4, "it still lists")
	require.ErrorIs(t, registry.All()[3].Err, ErrSignIn)

	registry.SetInSearch("subsonic:1", false)
	registry.SetInSearch("nowhere", false)
	assert.False(t, registry.All()[1].InSearch)

	registry.Rename("subsonic:1", "Basement")
	registry.Rename("nowhere", "Nowhere")
	assert.Equal(t, []string{LocalKey, "plex:4", "subsonic:1", "subsonic:2"}, keysOf(registry.All()),
		"a renamed source takes its place by its new name")

	player, err := registry.Lookup("subsonic:1")
	require.NoError(t, err)
	assert.Equal(t, silent{name: "attic"}, player.Open, "it plays on as it was")

	registry.Remove("subsonic:1")
	registry.Remove("nowhere")

	_, err = registry.Lookup("subsonic:1")
	require.ErrorIs(t, err, errUnknownSource)
	assert.Equal(t, []string{LocalKey, "plex:4", "subsonic:2"}, keysOf(registry.All()))
}

// TestRegistryOffer covers the orders a listed source is given while it stays listed:
//   - its followers hear of them, and it does not count as built again.
//   - the same orders again, a key the registry does not list, and orders worked out for an earlier build of the
//     source change nothing.
//   - the registry stores a copy of the orders, which a later change to them leaves alone.
func TestRegistryOffer(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		registry := NewRegistry()
		registry.Put(&Connection{
			Open: silent{name: "attic"}, Key: "subsonic:1", Name: "Attic", Sorts: catalog.AlbumSorts(),
		})

		listings := registry.Subscribe(t.Context())
		first := <-listings

		orders := Sorting{
			Albums:     []catalog.AlbumSort{catalog.SortAdded, catalog.SortGenre},
			Reversible: []catalog.AlbumSort{catalog.SortGenre},
			Artists:    catalog.ArtistSorts(),
			Tracks:     catalog.TrackSorts(),
		}

		registry.Offer("subsonic:1", registry.Built("subsonic:1"), &orders)

		told := <-listings
		assert.Equal(t, orders, told.Sources[0].Sorting())
		assert.Equal(t, first.Builds, told.Builds, "the source is not built again")

		player, err := registry.Lookup("subsonic:1")
		require.NoError(t, err)
		assert.Equal(t, silent{name: "attic"}, player.Open, "it plays on as it was")

		orders.Albums[0] = catalog.SortRandom
		assert.Equal(t, catalog.SortAdded, registry.All()[0].Sorts[0], "the registry keeps its own copy")

		orders.Albums[0] = catalog.SortAdded
		registry.Offer("subsonic:1", 1, &orders)
		registry.Offer("nowhere", registry.Built("nowhere"), &orders)
		registry.Offer("subsonic:1", 0, &Sorting{Albums: nil, Reversible: nil, Artists: nil, Tracks: nil})
		synctest.Wait()

		select {
		case again := <-listings:
			require.Fail(t, "the same orders were told again", "%v", again)
		default:
		}
	})
}

// TestRegistryBuilt covers the number of a source's last put. Each put has a new one, also after the source was
// removed, and a key that is not listed has none.
func TestRegistryBuilt(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	server := listedAs("subsonic:1", "Attic")
	assert.Zero(t, registry.Built(server.Key))

	registry.Put(&server)

	first := registry.Built(server.Key)
	assert.NotZero(t, first)

	registry.Put(&server)

	second := registry.Built(server.Key)
	assert.Greater(t, second, first)

	registry.Remove(server.Key)
	assert.Zero(t, registry.Built(server.Key))

	registry.Put(&server)
	assert.Greater(t, registry.Built(server.Key), second)
}

// TestRegistryOrigin covers the origin of a source, which has the revision of its last put. A source that
// only plays is at revision 0. The origin of a source that is not in the registry, such as a removed one, is
// not known.
func TestRegistryOrigin(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	server := listedAs("subsonic:1", "Attic")
	server.Revision = 4

	_, held := registry.Origin(server.Key)
	assert.False(t, held)

	registry.Put(&server)

	from, held := registry.Origin(server.Key)
	assert.True(t, held)
	assert.Equal(t, Origin{Key: "subsonic:1", Revision: 4}, from)
	assert.Equal(t, server.Origin(), from)

	registry.Remove(server.Key)

	_, held = registry.Origin(server.Key)
	assert.False(t, held)

	registry.Register(RadioKey, Player{})

	from, held = registry.Origin(RadioKey)
	assert.True(t, held)
	assert.Equal(t, Origin{Key: RadioKey, Revision: 0}, from)
}

// pasted is a source that reads every link as one track of its own name.
type pasted struct {
	// name names the source in the tracks it reads.
	name string
}

// Link reads raw as one track named after the source and the link.
//
// Parameters:
//   - raw: the link.
//
// Returns:
//   - []catalog.Track: the track.
//   - int: 0, since the track to play comes first.
//   - error: the failure of a source that opens nothing, for a link that reads "bad".
func (p pasted) Link(_ context.Context, raw string) ([]catalog.Track, int, error) {
	if raw == "bad" {
		return nil, 0, errNoStream
	}

	return []catalog.Track{{Source: p.name, Ref: raw}}, 0, nil
}

// TestRegistryLinks covers reading links through the first listed source that reads them:
//   - none while no source does.
//   - the source in its place once it is signed in again.
//   - the next one once it is removed.
//   - never one that could not be built.
//   - a link it cannot read, whose failure includes the link's place.
func TestRegistryLinks(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()

	_, _, err := registry.Links(t.Context(), []string{"https://youtu.be/a"})
	require.ErrorIs(t, err, errNoLinks)

	registry.Put(&Connection{Key: LocalKey, Name: "Local"})
	registry.Put(&Connection{Link: pasted{name: "first"}, Key: "youtube:1", Name: "Alpha"})
	registry.Put(&Connection{Link: pasted{name: "second"}, Key: "youtube:2", Name: "Beta"})
	registry.Put(&Connection{Link: pasted{name: "down"}, Key: "youtube:3", Name: "Aardvark", Err: ErrSignIn})

	tracks, start, err := registry.Links(t.Context(), []string{"a", "b"})
	require.NoError(t, err)
	assert.Zero(t, start)
	assert.Equal(t, []catalog.Track{{Source: "first", Ref: "a"}, {Source: "first", Ref: "b"}}, tracks,
		"the first listed source that plays reads every link")

	registry.Put(&Connection{Link: pasted{name: "again"}, Key: "youtube:1", Name: "Alpha"})

	tracks, _, err = registry.Links(t.Context(), []string{"a"})
	require.NoError(t, err)
	assert.Equal(t, "again", tracks[0].Source, "a source signed in again reads in its place")

	registry.Remove("youtube:1")

	tracks, _, err = registry.Links(t.Context(), []string{"a"})
	require.NoError(t, err)
	assert.Equal(t, "second", tracks[0].Source, "the next source reads once the first is removed")

	_, _, err = registry.Links(t.Context(), []string{"a", "bad"})
	require.ErrorIs(t, err, errNoStream)
	require.ErrorContains(t, err, "link 2")
}

// TestCompareNamed covers the order of sources by key and name:
//   - The local files come first, whatever their name.
//   - The rest follow by name, ignoring case.
//   - Names that match ignoring case fall back to the name with its case and then to the key.
func TestCompareNamed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// aKey and aName are the key and name of one source.
		aKey, aName string
		// bKey and bName are the key and name of the other source.
		bKey, bName string
		// want is the sign of the order. It is -1 when a comes first, 1 when b does, and 0 for one
		// source.
		want int
	}{
		{name: "local before an earlier name", aKey: LocalKey, aName: "Zzz", bKey: "plex:1", bName: "Attic", want: -1},
		{name: "local after nothing", aKey: "plex:1", aName: "Attic", bKey: LocalKey, bName: "Zzz", want: 1},
		{name: "name ignoring case", aKey: "subsonic:9", aName: "attic", bKey: "plex:1", bName: "Den", want: -1},
		{name: "name with its case", aKey: "subsonic:1", aName: "attic", bKey: "subsonic:9", bName: "Attic", want: 1},
		{name: "key for one name", aKey: "subsonic:3", aName: "Attic", bKey: "subsonic:9", bName: "Attic", want: -1},
		{name: "one source", aKey: "subsonic:3", aName: "Attic", bKey: "subsonic:3", bName: "Attic", want: 0},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, CompareNamed(test.aKey, test.aName, test.bKey, test.bName))
		})
	}
}

// keysOf returns the keys of sources.
//
// Parameters:
//   - all: the sources.
//
// Returns:
//   - []string: their keys, in order.
func keysOf(all []Connection) []string {
	keys := make([]string, 0, len(all))
	for i := range all {
		keys = append(keys, all[i].Key)
	}

	return keys
}

// keptStars is a server that keeps no favorites yet and takes every change.
type keptStars struct{}

// Star takes the change.
//
// Returns:
//   - error: always nil.
func (keptStars) Star(context.Context, StarRefs) error { return nil }

// Starred lists no favorites.
//
// Returns:
//   - Starred: always the zero Starred.
//   - error: always nil.
func (keptStars) Starred(context.Context) (Starred, error) { return Starred{}, nil }

// Unstar takes the change.
//
// Returns:
//   - error: always nil.
func (keptStars) Unstar(context.Context, StarRefs) error { return nil }

// TestRegistryStars covers finding the server that keeps a listed source's favorites. A source
// without such a server and one the registry does not list have none.
func TestRegistryStars(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	registry.Put(&Connection{Key: "subsonic:1", Name: "attic", Stars: keptStars{}})
	registry.Put(&Connection{Key: LocalKey, Name: "Local"})

	stars, listed := registry.Stars("subsonic:1")
	assert.True(t, listed)
	assert.Equal(t, keptStars{}, stars)

	stars, listed = registry.Stars(LocalKey)
	assert.True(t, listed)
	assert.Nil(t, stars)

	_, listed = registry.Stars("jellyfin:9")
	assert.False(t, listed)
}
