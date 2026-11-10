// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestTargets covers how Targets selects:
//   - An empty scope selects the participants in search in their given order.
//   - A scope selects the one participant whose Key or Name it is, even when that participant is
//     out of search.
//   - A Key match comes before a Name match.
//   - A scope that matches no participant, or only part of a name, selects none.
func TestTargets(t *testing.T) {
	t.Parallel()

	// lineup is the participants the cases select from, in display order. The second Navidrome
	// server is named local, a name the local files go by. So a scope of "local" matches both its
	// Name and the local files' Key.
	lineup := []Participant{
		{Searcher: &fakeSource{}, Key: "local", Name: "Local", InSearch: true},
		{Searcher: &fakeSource{}, Key: "subsonic:3", Name: "attic", InSearch: true},
		{Searcher: &fakeSource{}, Key: "plex:7", Name: "plex", InSearch: false},
		{Searcher: &fakeSource{}, Key: "jellyfin:5", Name: "den", InSearch: true},
		{Searcher: &fakeSource{}, Key: "subsonic:9", Name: "local", InSearch: false},
	}

	// tests lists each participant list and scope, and the keys Targets should select.
	tests := []struct {
		// name names the case.
		name string
		// scope is the scope to select with.
		scope string
		// all is the participants to select from.
		all []Participant
		// want is the Key of each participant Targets should select, in order.
		want []string
	}{
		{
			name: "empty scope keeps the participants in search in order",
			all:  lineup,
			want: []string{"local", "subsonic:3", "jellyfin:5"},
		},
		{
			name: "empty scope with none in search",
			all:  []Participant{lineup[2], lineup[4]},
			want: []string{},
		},
		{
			name: "empty scope with no participants",
			all:  nil,
			want: []string{},
		},
		{
			name:  "scope by key out of search",
			scope: "plex:7",
			all:   lineup,
			want:  []string{"plex:7"},
		},
		{
			name:  "scope by name",
			scope: "attic",
			all:   lineup,
			want:  []string{"subsonic:3"},
		},
		{
			name:  "scope by name out of search",
			scope: "plex",
			all:   lineup,
			want:  []string{"plex:7"},
		},
		{
			name:  "key match comes before an earlier name match",
			scope: "local",
			all:   []Participant{lineup[4], lineup[0]},
			want:  []string{"local"},
		},
		{
			name:  "unknown scope",
			scope: "spotify",
			all:   lineup,
			want:  []string{},
		},
		{
			name:  "scope matches names exactly",
			scope: "Attic",
			all:   lineup,
			want:  []string{},
		},
		{
			name:  "scope matches whole names only",
			scope: "pap",
			all:   lineup,
			want:  []string{},
		},
		{
			name:  "scope with no participants",
			scope: "attic",
			all:   nil,
			want:  []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, keys(Targets(tt.all, tt.scope)))
		})
	}
}

// TestTargetsCopies covers Targets returning the participants themselves in a new slice, so a
// caller that changes what it was given leaves the full list alone.
func TestTargetsCopies(t *testing.T) {
	t.Parallel()

	// tests lists each scope, which selects through a different path.
	tests := []struct {
		// name names the case.
		name string
		// scope is the scope to select with.
		scope string
	}{
		{name: "every participant in search", scope: ""},
		{name: "one participant by key", scope: "subsonic:3"},
		{name: "one participant by name", scope: "attic"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			attic := &fakeSource{}
			all := []Participant{{Searcher: attic, Key: "subsonic:3", Name: "attic", InSearch: true}}

			got := Targets(all, tt.scope)
			require.Len(t, got, 1)
			assert.Same(t, attic, got[0].Searcher)

			got[0].InSearch = false

			assert.True(t, all[0].InSearch)
		})
	}
}

// TestCompare covers the order Compare sorts participants into:
//   - Local comes first, whatever its name.
//   - The rest follow by name, ignoring case.
//   - Names that match ignoring case fall back to the key.
func TestCompare(t *testing.T) {
	t.Parallel()

	// all is the participants to sort, out of order. Two Navidrome servers share a name but for
	// its case, and Local's name would sort it last.
	all := []Participant{
		{Searcher: &fakeSource{}, Key: "subsonic:9", Name: "attic", InSearch: true},
		{Searcher: &fakeSource{}, Key: "plex:7", Name: "Zebra", InSearch: false},
		{Searcher: &fakeSource{}, Key: "subsonic:3", Name: "Attic", InSearch: true},
		{Searcher: &fakeSource{}, Key: "local", Name: "Zzz", InSearch: true},
		{Searcher: &fakeSource{}, Key: "jellyfin:5", Name: "den", InSearch: true},
	}

	slices.SortStableFunc(all, Compare)

	assert.Equal(t, []string{"local", "subsonic:3", "subsonic:9", "jellyfin:5", "plex:7"}, keys(all))
	assert.Zero(t, Compare(all[1], all[1]))
}

// keys returns the Key of each participant, in order, and an empty list for none.
//
// Parameters:
//   - participants: the participants.
//
// Returns:
//   - []string: the keys.
func keys(participants []Participant) []string {
	out := make([]string, 0, len(participants))
	for _, p := range participants {
		out = append(out, p.Key)
	}

	return out
}

// TestLimit covers the limit a search asks each source by: [LimitAll] when every source is
// searched, and [LimitOne] when one source is in scope.
func TestLimit(t *testing.T) {
	t.Parallel()

	assert.Equal(t, LimitAll, Limit(""))
	assert.Equal(t, LimitOne, Limit("subsonic:3"))
	assert.Equal(t, LimitOne, Limit("attic"))
}
