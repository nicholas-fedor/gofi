// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"testing"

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
	require.ErrorIs(t, err, ErrUnknownSource)
	assert.Empty(t, registry.All(), "a registered player lists nowhere")
}

// TestRegistryListed covers the listed sources:
//   - the local files first and the others by name, whatever their case.
//   - a source put again in place of the first.
//   - one that could not be built, which lists but plays nothing.
//   - a source left out of search.
//   - a source renamed, which keeps its player.
//   - a source removed, which lists and plays no more.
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
	require.ErrorIs(t, err, ErrUnknownSource, "a source that could not be built plays nothing")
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
	require.ErrorIs(t, err, ErrUnknownSource)
	assert.Equal(t, []string{LocalKey, "plex:4", "subsonic:2"}, keysOf(registry.All()))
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
//   - int: 0, the track to play first.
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
//   - a link it cannot read, which names the link.
func TestRegistryLinks(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()

	_, _, err := registry.Links(t.Context(), []string{"https://youtu.be/a"})
	require.ErrorIs(t, err, ErrNoLinks)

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
