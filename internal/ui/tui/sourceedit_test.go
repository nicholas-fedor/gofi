// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/search"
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
			set.counted(tt.dropped, 7)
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
