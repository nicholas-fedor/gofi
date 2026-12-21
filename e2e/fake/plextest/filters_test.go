// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestServeFilter covers the choices of each library's genre and decade filters:
//   - the genres by name with each library's own tag IDs.
//   - the decade of its albums.
//   - none for a library without albums.
//   - each choice's path to its albums.
func TestServeFilter(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{1, 0})

	// tests lists each filter asked for and the choices it should list.
	tests := []struct {
		// name names the case.
		name string
		// target is the path and query asked for.
		target string
		// want are the choices.
		want []choice
	}{
		{
			name: "genres", target: "/library/sections/3/genre?type=9",
			want: []choice{{
				FastKey: "/library/sections/3/all?genre=301&type=9", Key: "301", Title: "Trip Hop", Type: "genre",
			}},
		},
		{
			name: "decades", target: "/library/sections/3/decade?type=9",
			want: []choice{{
				FastKey: "/library/sections/3/all?decade=1990&type=9", Key: "1990", Title: "1990s", Type: "decade",
			}},
		},
		{name: "genres of no albums", target: "/library/sections/4/genre?type=9", want: []choice{}},
		{name: "decades of no albums", target: "/library/sections/4/decade?type=9", want: []choice{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			listed := decode[choiceListing](t, get(t, fake, tt.target)).MediaContainer
			assert.Equal(t, tt.want, listed.Directory)
			assert.Len(t, tt.want, listed.Size)
		})
	}
}

// TestServeFilterGenreOrder covers a library with two genres listing them by name, each with the
// tag ID that library keys it with.
func TestServeFilterGenreOrder(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{0, 1})

	listed := decode[choiceListing](t, get(t, fake, "/library/sections/4/genre?type=9")).MediaContainer

	keys := make([]string, 0, len(listed.Directory))
	for _, listedChoice := range listed.Directory {
		keys = append(keys, listedChoice.Key+" "+listedChoice.Title)
	}

	assert.Equal(t, []string{"402 Downtempo", "401 Trip Hop"}, keys)
}

// TestServeFilterRefusals covers the filter requests the fake refuses, which are choices of another
// item type than albums and a filter it does not list.
func TestServeFilterRefusals(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{1, 0})

	status, _ := send(t, fake, http.MethodGet, "/library/sections/3/genre?type=8", fake.ServerToken())
	assert.Equal(t, http.StatusBadRequest, status)

	status, _ = send(t, fake, http.MethodGet, "/library/sections/3/genre", fake.ServerToken())
	assert.Equal(t, http.StatusBadRequest, status)

	status, _ = send(t, fake, http.MethodGet, "/library/sections/3/mood?type=9", fake.ServerToken())
	assert.Equal(t, http.StatusNotFound, status)
}

// TestServeListingShelves covers a page of albums kept to one genre or one decade, in the sort
// asked for, with the kept albums' total. A tag ID the library does not key lists none, and a
// decade that is not a year is refused.
func TestServeListingShelves(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{3, 2})

	// tests lists each listing asked for and what the fake lists.
	tests := []struct {
		// name names the case.
		name string
		// target is the path and query asked for.
		target string
		// want are the rating keys of the albums listed.
		want []string
		// total is how many albums the listing holds.
		total int
	}{
		{
			name: "genre", target: listingTarget("3", albumType, byTitle, 0, 10) + "&genre=301",
			want: []string{"320", "321", "322"}, total: 3,
		},
		{
			name: "another library's tag ID", target: listingTarget("3", albumType, newestFirst, 0, 10) + "&genre=402",
			want: []string{}, total: 0,
		},
		{
			name: "own genre", target: listingTarget("4", albumType, newestFirst, 1, 10) + "&genre=402",
			want: []string{"421"}, total: 2,
		},
		{
			name: "decade", target: listingTarget("4", albumType, newestFirst, 0, 10) + "&decade=2000",
			want: []string{"420", "421"}, total: 2,
		},
		{
			name: "other decade", target: listingTarget("3", albumType, newestFirst, 0, 10) + "&decade=2000",
			want: []string{}, total: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			listed := decode[listing](t, get(t, fake, tt.target)).MediaContainer
			assert.Equal(t, tt.want, keysOf(listed.Metadata))
			assert.Equal(t, tt.total, listed.TotalSize)
		})
	}

	status, _ := send(t, fake, http.MethodGet, listingTarget("3", albumType, newestFirst, 0, 10)+"&decade=x",
		fake.ServerToken())
	assert.Equal(t, http.StatusBadRequest, status)
}
