// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
)

// TestSourceSetDrop covers removing a source from the set: the active source stays active when
// another one goes, and the first source becomes active, in a new generation, when the active
// one goes. A key the set does not hold changes nothing.
func TestSourceSetDrop(t *testing.T) {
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

			set := newSourceSet(t.Context(), lineup(t, 4))
			set.tallied(tt.dropped, kindAlbums, 7)
			require.True(t, set.activate(tt.active))

			_, before := set.generation()

			assert.Equal(t, tt.switched, set.drop(tt.dropped))

			active, ok := set.active()
			require.True(t, ok)
			assert.Equal(t, tt.want, active.Key)
			assert.Len(t, set.all(), tt.left)

			_, after := set.generation()
			assert.Equal(t, tt.switched, after != before, "only a switch starts a new generation")

			_, counted := set.total(tt.dropped)
			assert.Equal(t, tt.dropped == "s9", counted, "a removed source forgets its count")
		})
	}
}

// TestSourceSetAdd covers a server the user added joining the set after the local files and
// among the other servers by name, the active source staying active as the list shifts, and a
// key the set already holds changing nothing.
func TestSourceSetAdd(t *testing.T) {
	t.Parallel()

	server := func(key, name string) Source {
		return Source{Key: key, Name: name, Kind: "subsonic", Status: StatusUnchecked, InSearch: true}
	}

	set := newSourceSet(t.Context(), []Source{
		{Key: sources.LocalKey, Name: localName, Kind: sources.LocalKey}, server("b:1", "beta"), server("d:2", "Delta"),
	})
	require.True(t, set.activate("d:2"))

	set.add(server("a:3", "Alpha"))
	set.add(server("c:4", "charlie"))
	set.add(server("z:5", "Zulu"))
	set.add(server("c:4", "again"))

	keys := make([]string, 0, 6)
	for _, src := range set.all() {
		keys = append(keys, src.Key)
	}

	assert.Equal(t, []string{sources.LocalKey, "a:3", "b:1", "c:4", "d:2", "z:5"}, keys)

	active, ok := set.active()
	require.True(t, ok)
	assert.Equal(t, "d:2", active.Key)

	alone := newSourceSet(t.Context(), nil)
	alone.add(server("a:1", "Alpha"))

	only, ok := alone.active()
	require.True(t, ok)
	assert.Equal(t, "a:1", only.Key)
}

// TestSourceSetReplace covers a server signed in to again taking its old place and starting its
// count over, whether it is the active source, and a key the set does not hold changing
// nothing.
func TestSourceSetReplace(t *testing.T) {
	t.Parallel()

	set := newSourceSet(t.Context(), lineup(t, 3))
	set.tallied("s1", kindAlbums, 7)
	require.True(t, set.activate("s1"))

	assert.True(t, set.replace(Source{Key: "s1", Name: "again", Status: StatusUnchecked}))

	src, ok := set.byKey("s1")
	require.True(t, ok)
	assert.Equal(t, "again", src.Name)

	_, counted := set.total("s1")
	assert.False(t, counted)

	assert.False(t, set.replace(Source{Key: "s2", Name: "other"}))
	assert.False(t, set.replace(Source{Key: "s9", Name: "nowhere"}))
	assert.Len(t, set.all(), 3)
}

// TestSourceSetMarkInSearch covers putting a source in search or leaving it out, which the
// search participants then carry, and a key the set does not hold changing nothing.
func TestSourceSetMarkInSearch(t *testing.T) {
	t.Parallel()

	set := newSourceSet(t.Context(), lineup(t, 2))

	set.markInSearch("s1", false)
	set.markInSearch("s9", false)

	inSearch := make([]bool, 0, 2)
	for _, member := range set.participants() {
		inSearch = append(inSearch, member.InSearch)
	}

	assert.Equal(t, []bool{true, false}, inSearch)
}

// TestSearchStateSetMembers covers replacing the sources a search asks, kept in the search's
// order: the local files first, then the rest by name.
func TestSearchStateSetMembers(t *testing.T) {
	t.Parallel()

	s := newSearchState(t.Context(), nil)

	s.setMembers([]search.Participant{
		{Searcher: nil, Key: "plex:4", Name: "Plex", InSearch: false},
		{Searcher: nil, Key: "jellyfin:2", Name: "Jellyfin", InSearch: true},
		{Searcher: nil, Key: "local", Name: localName, InSearch: true},
	})

	keys := make([]string, 0, len(s.members))
	for _, member := range s.members {
		keys = append(keys, member.Key)
	}

	assert.Equal(t, []string{"local", "jellyfin:2", "plex:4"}, keys)
}

// TestSourceSetReplaceRenamed covers a server renamed in an edit moving among the other servers
// by its new name, after the local files, while the active source stays active.
func TestSourceSetReplaceRenamed(t *testing.T) {
	t.Parallel()

	set := newSourceSet(t.Context(), []Source{
		{Key: sources.LocalKey, Name: localName},
		{Key: "a:1", Name: "Alpha"},
		{Key: "m:2", Name: "Mid"},
		{Key: "z:3", Name: "Zulu"},
	})
	require.True(t, set.activate("m:2"))

	assert.False(t, set.replace(Source{Key: "a:1", Name: "Yankee"}))

	keys := make([]string, 0, 4)
	for _, src := range set.all() {
		keys = append(keys, src.Key)
	}

	assert.Equal(t, []string{sources.LocalKey, "m:2", "a:1", "z:3"}, keys)

	active, ok := set.active()
	require.True(t, ok)
	assert.Equal(t, "m:2", active.Key, "the active source stays active")

	assert.True(t, set.replace(Source{Key: "m:2", Name: "Aardvark"}))

	active, _ = set.active()
	assert.Equal(t, "m:2", active.Key)
	assert.Equal(t, 1, set.position())
}
