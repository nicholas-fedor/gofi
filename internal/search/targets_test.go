// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestCompare covers the order Compare sorts participants into:
//   - Local comes first, whatever its name.
//   - The rest follow by name, ignoring case.
//   - Names that match ignoring case fall back to the name with its case, as the sidebar
//     orders them, before the key.
func TestCompare(t *testing.T) {
	t.Parallel()

	// all is the participants to sort, out of order. Two Navidrome servers share a name but for
	// its case, and Local's name would sort it last.
	all := []Participant{
		{Searcher: &fakeSource{}, Key: "subsonic:9", Name: "Attic", InSearch: true},
		{Searcher: &fakeSource{}, Key: "plex:7", Name: "Zebra", InSearch: false},
		{Searcher: &fakeSource{}, Key: "subsonic:3", Name: "attic", InSearch: true},
		{Searcher: &fakeSource{}, Key: "local", Name: "Zzz", InSearch: true},
		{Searcher: &fakeSource{}, Key: "jellyfin:5", Name: "den", InSearch: true},
	}

	slices.SortStableFunc(all, Compare)

	assert.Equal(t, []string{"local", "subsonic:9", "subsonic:3", "jellyfin:5", "plex:7"}, keys(all))
	assert.Zero(t, Compare(all[1], all[1]))
}

// TestLimit covers the limit a search asks each source by: [LimitAll] when every source is
// searched, and [LimitOne] when one source is in scope.
func TestLimit(t *testing.T) {
	t.Parallel()

	assert.Equal(t, LimitAll, Limit(""))
	assert.Equal(t, LimitOne, Limit("subsonic:3"))
	assert.Equal(t, LimitOne, Limit("attic"))
}
