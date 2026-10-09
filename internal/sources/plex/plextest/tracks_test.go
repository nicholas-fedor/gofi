// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestServeTracks covers the sync's track listing: a page of a library's tracks with their
// files, a page past the end, and the library's total either way.
func TestServeTracks(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{3, 0})

	// tests lists each page of tracks asked for.
	tests := []struct {
		// name names the case.
		name string
		// target is the path and query asked for.
		target string
		// want are the rating keys of the tracks listed.
		want []string
	}{
		{name: "first page", target: "/library/sections/3/all?type=10&X-Plex-Container-Start=0&X-Plex-Container-Size=2", want: []string{"3-0", "3-1"}},
		{name: "past the end", target: "/library/sections/3/all?type=10&X-Plex-Container-Start=5&X-Plex-Container-Size=2", want: []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			listed := decode[listing](t, get(t, fake, tt.target)).MediaContainer
			assert.Equal(t, 3, listed.TotalSize)

			keys := make([]string, 0, len(listed.Metadata))

			for _, track := range listed.Metadata {
				keys = append(keys, track.RatingKey)
				assert.Equal(t, "Album 3", track.ParentTitle)
				assert.Equal(t, "/library/parts/"+track.RatingKey+"/1/file.flac", track.Media[0].Part[0].Key)
			}

			assert.Equal(t, tt.want, keys)
		})
	}
}

// TestTrackCounts covers counting the one-track listings that read a library's total, and no
// other listing.
func TestTrackCounts(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{3, 2})

	get(t, fake, "/library/sections/3/all?type=10&X-Plex-Container-Start=0&X-Plex-Container-Size=1")
	get(t, fake, "/library/sections/4/all?type=10&X-Plex-Container-Start=0&X-Plex-Container-Size=1")
	get(t, fake, "/library/sections/3/all?type=10&X-Plex-Container-Start=1&X-Plex-Container-Size=1")
	get(t, fake, "/library/sections/3/all?type=9&sort=addedAt:desc&X-Plex-Container-Start=0&X-Plex-Container-Size=1")

	assert.Equal(t, 2, fake.Counts())
}

// TestPaging covers reading a listing's page, and refusing one that is missing, not a number,
// starts before the first item, or holds none.
func TestPaging(t *testing.T) {
	t.Parallel()

	// tests lists each page query and how paging reads it.
	tests := []struct {
		// name names the case.
		name string
		// query is the request's query string.
		query string
		// start is how many items to skip.
		start int
		// size is the most items to list.
		size int
		// ok is whether the page is one the fake answers.
		ok bool
	}{
		{name: "page", query: "X-Plex-Container-Start=5&X-Plex-Container-Size=10", start: 5, size: 10, ok: true},
		{name: "missing", query: "", start: 0, size: 0, ok: false},
		{name: "not a number", query: "X-Plex-Container-Start=x&X-Plex-Container-Size=10", start: 0, size: 0, ok: false},
		{name: "before the first", query: "X-Plex-Container-Start=-1&X-Plex-Container-Size=10", start: 0, size: 0, ok: false},
		{name: "none", query: "X-Plex-Container-Start=0&X-Plex-Container-Size=0", start: 0, size: 0, ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			start, size, ok := paging(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?"+tt.query, http.NoBody))
			require.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.start, start)
			assert.Equal(t, tt.size, size)
		})
	}
}

// TestServeTracksBadPaging covers the track listing refusing a page it does not answer.
func TestServeTracksBadPaging(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{3, 0})

	status, _ := send(t, fake, http.MethodGet, "/library/sections/3/all?type=10", fake.ServerToken())
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Zero(t, fake.Counts())
}
