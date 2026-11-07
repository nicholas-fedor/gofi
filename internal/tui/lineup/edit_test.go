// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lineup

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestLineupDrop covers removing a source from the lineup: the active source stays active when
// another one goes, and the first source becomes active, in a new generation, when the active
// one goes. A key the lineup does not hold changes nothing.
func TestLineupDrop(t *testing.T) {
	t.Parallel()

	// tests lists each removal with the source active before and after it.
	tests := []struct {
		// name names the case.
		name string
		// active is the key of the source active before the removal.
		active string
		// dropped is the key of the removed source.
		dropped string
		// want is the key of the source active after it.
		want string
		// switched is whether the active source changes.
		switched bool
		// left is how many sources stay.
		left int
	}{
		{name: "before the active one", active: "s2", dropped: "s0", want: "s2", left: 3},
		{name: "after the active one", active: "s1", dropped: "s3", want: "s1", left: 3},
		{name: "the active one", active: "s2", dropped: "s2", want: "s0", switched: true, left: 3},
		{name: "unknown", active: "s1", dropped: "s9", want: "s1", left: 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			set := New(t.Context(), mockSources(t, 4))
			set.Tallied(tt.dropped, Albums, 7)
			require.True(t, set.Activate(tt.active))

			_, before := set.Generation()

			assert.Equal(t, tt.switched, set.Drop(tt.dropped))

			active, ok := set.Active()
			require.True(t, ok)
			assert.Equal(t, tt.want, active.Key)
			assert.Len(t, set.All(), tt.left)

			_, after := set.Generation()
			assert.Equal(t, tt.switched, after != before, "only a switch starts a new generation")

			_, counted := set.Total(tt.dropped)
			assert.Equal(t, tt.dropped == "s9", counted, "a removed source forgets its count")
		})
	}
}

// TestLineupAdd covers a server the user added joining the lineup after the local files and among
// the other servers by name. The active source stays active as the list shifts. A key the lineup
// already holds changes nothing.
func TestLineupAdd(t *testing.T) {
	t.Parallel()

	server := func(key, name string) source.Connection {
		return source.Connection{Key: key, Name: name, Kind: "subsonic", Label: "Subsonic", Status: source.StatusUnchecked, InSearch: true}
	}

	set := New(t.Context(), []source.Connection{
		{Key: source.LocalKey, Name: localName, Kind: source.LocalKey}, server("b:1", "beta"), server("d:2", "Delta"),
	})
	require.True(t, set.Activate("d:2"))

	set.Add(new(server("a:3", "Alpha")))
	set.Add(new(server("c:4", "charlie")))
	set.Add(new(server("z:5", "Zulu")))
	set.Add(new(server("c:4", "again")))

	keys := make([]string, 0, 6)
	for _, src := range set.All() {
		keys = append(keys, src.Key)
	}

	assert.Equal(t, []string{source.LocalKey, "a:3", "b:1", "c:4", "d:2", "z:5"}, keys)

	active, ok := set.Active()
	require.True(t, ok)
	assert.Equal(t, "d:2", active.Key)

	alone := New(t.Context(), nil)
	alone.Add(new(server("a:1", "Alpha")))

	only, ok := alone.Active()
	require.True(t, ok)
	assert.Equal(t, "a:1", only.Key)
}

// TestLineupReplace covers a server signed in to again taking its old place and starting its count
// over. It also checks whether the server is the active source. A key the lineup does not hold
// changes nothing.
func TestLineupReplace(t *testing.T) {
	t.Parallel()

	set := New(t.Context(), mockSources(t, 3))
	set.Tallied("s1", Albums, 7)
	require.True(t, set.Activate("s1"))

	assert.True(t, set.Replace(&source.Connection{Key: "s1", Name: "again", Status: source.StatusUnchecked}))

	src, ok := set.ByKey("s1")
	require.True(t, ok)
	assert.Equal(t, "again", src.Name)

	_, counted := set.Total("s1")
	assert.False(t, counted)

	assert.False(t, set.Replace(&source.Connection{Key: "s2", Name: "other"}))
	assert.False(t, set.Replace(&source.Connection{Key: "s9", Name: "nowhere"}))
	assert.Len(t, set.All(), 3)
}

// TestLineupMarkInSearch covers putting a source in search or leaving it out, which the
// search participants then carry, and a key the lineup does not hold changing nothing.
func TestLineupMarkInSearch(t *testing.T) {
	t.Parallel()

	set := New(t.Context(), mockSources(t, 2))

	set.MarkInSearch("s1", false)
	set.MarkInSearch("s9", false)

	inSearch := make([]bool, 0, 2)
	for _, member := range set.Participants() {
		inSearch = append(inSearch, member.InSearch)
	}

	assert.Equal(t, []bool{true, false}, inSearch)
}

// TestLineupReplaceRenamed covers a server renamed in an edit moving among the other servers
// by its new name, after the local files, while the active source stays active.
func TestLineupReplaceRenamed(t *testing.T) {
	t.Parallel()

	set := New(t.Context(), []source.Connection{
		{Key: source.LocalKey, Name: localName},
		{Key: "a:1", Name: "Alpha"},
		{Key: "m:2", Name: "Mid"},
		{Key: "z:3", Name: "Zulu"},
	})
	require.True(t, set.Activate("m:2"))

	assert.False(t, set.Replace(&source.Connection{Key: "a:1", Name: "Yankee"}))

	keys := make([]string, 0, 4)
	for _, src := range set.All() {
		keys = append(keys, src.Key)
	}

	assert.Equal(t, []string{source.LocalKey, "m:2", "a:1", "z:3"}, keys)

	active, ok := set.Active()
	require.True(t, ok)
	assert.Equal(t, "m:2", active.Key, "the active source stays active")

	assert.True(t, set.Replace(&source.Connection{Key: "m:2", Name: "Aardvark"}))

	active, _ = set.Active()
	assert.Equal(t, "m:2", active.Key)
	assert.Equal(t, 1, set.position())
}

// listingOf returns a registry listing of sources, each put builds times.
//
// Parameters:
//   - builds: how many times each was put.
//   - sources: the sources, in display order.
//
// Returns:
//   - source.Listing: the listing.
func listingOf(builds uint64, sources ...source.Connection) source.Listing {
	counted := make(map[string]uint64, len(sources))
	for i := range sources {
		counted[sources[i].Key] = builds
	}

	return source.Listing{Builds: counted, Sources: sources}
}

// TestLineupTake covers the lineup following the source registry:
//   - a source added elsewhere shows.
//   - a source keeps the status its calls told and its counts while the registry has not built it
//     again, and loses both once it has.
//   - a count told before the source's first listing stays.
//   - a removed active source makes the first one active in a new generation.
func TestLineupTake(t *testing.T) {
	t.Parallel()

	list := mockSources(t, 3)
	set := New(t.Context(), list)
	require.True(t, set.Activate("s1"))

	_, gen := set.Generation()
	set.Report(gen, "s1", errUnreachable)
	set.Tallied("s1", Albums, 12)

	assert.False(t, set.Take(&source.Listing{Builds: map[string]uint64{"s0": 1, "s1": 1, "s2": 1}, Sources: list}))

	held, ok := set.ByKey("s1")
	require.True(t, ok)
	assert.Equal(t, source.StatusOf(errUnreachable), held.Status, "a call's status stays over its first listing")

	added := mockSources(t, 4)[3]
	set.Add(&added)
	set.Tallied(added.Key, Albums, 3)

	assert.False(t, set.Take(new(listingOf(1, append(list, added)...))), "the active source stays")
	assert.Len(t, set.All(), 4)

	count, known := set.Total(added.Key)
	assert.True(t, known, "a count told before the first listing stays")
	assert.Equal(t, 3, count)

	held, ok = set.ByKey("s1")
	require.True(t, ok)
	assert.Equal(t, source.StatusOf(errUnreachable), held.Status, "the same build keeps the status")

	rebuilt := listingOf(1, append(list, added)...)
	rebuilt.Builds["s1"] = 2

	assert.False(t, set.Take(&rebuilt))

	held, ok = set.ByKey("s1")
	require.True(t, ok)
	assert.Equal(t, source.StatusUnchecked, held.Status, "a source built again starts over")

	_, known = set.Total("s1")
	assert.False(t, known, "and forgets its counts")

	_, before := set.Generation()

	assert.True(t, set.Take(new(listingOf(1, list[0], list[2]))), "the active source left")

	active, ok := set.Active()
	require.True(t, ok)
	assert.Equal(t, "s0", active.Key)

	_, after := set.Generation()
	assert.Greater(t, after, before, "a new generation")

	_, known = set.Total(added.Key)
	assert.False(t, known, "a removed source forgets its counts")

	empty := New(t.Context(), nil)
	assert.False(t, empty.Take(&source.Listing{Builds: nil, Sources: nil}), "nothing to switch from")
}

// TestLineupTakeLocalSearch covers the music folders keeping their place in search as the TUI
// holds it, whatever the registry lists, since search.local decides it.
func TestLineupTakeLocalSearch(t *testing.T) {
	t.Parallel()

	local := source.Connection{Key: source.LocalKey, Name: "Local", InSearch: true}
	set := New(t.Context(), []source.Connection{local})
	set.MarkInSearch(source.LocalKey, false)

	set.Take(new(listingOf(1, local)))

	held, ok := set.ByKey(source.LocalKey)
	require.True(t, ok)
	assert.False(t, held.InSearch)
}
