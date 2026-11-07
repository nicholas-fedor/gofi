// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestServerArtists covers pages cut from the whole index one getArtists call returns, in the
// server's order across its index groups. The index's size is the total. It also covers the
// refusals, which send nothing.
func TestServerArtists(t *testing.T) {
	t.Parallel()

	// tests lists each artist page asked of a server holding five albums by three artists, two
	// to an index group.
	tests := []struct {
		// name names the case.
		name string
		// wantErr is the error the page should fail with, or nil.
		wantErr error
		// want are the Refs of the artists on the page.
		want []string
		// query is the page asked for.
		query catalog.ListQuery
		// calls is how many getArtists calls the page should cost.
		calls int
	}{
		{name: "first page", query: catalog.ListQuery{Offset: 0, Limit: 2}, want: []string{"ar0", "ar1"}, calls: 1},
		{
			name: "page across index groups", query: catalog.ListQuery{Offset: 1, Limit: 2},
			want: []string{"ar1", "ar2"}, calls: 1,
		},
		{name: "short last page", query: catalog.ListQuery{Offset: 2, Limit: 2}, want: []string{"ar2"}, calls: 1},
		{name: "past the end", query: catalog.ListQuery{Offset: 5, Limit: 2}, want: []string{}, calls: 1},
		{name: "negative offset", query: catalog.ListQuery{Offset: -1, Limit: 2}, wantErr: catalog.ErrBadListQuery},
		{name: "empty page", query: catalog.ListQuery{Offset: 0, Limit: 0}, wantErr: catalog.ErrBadListQuery},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := connected(t, subsonictest.Catalog{Albums: 5, Total: true, OpenSubsonic: true})

			page, err := server.Artists(t.Context(), tt.query)
			assert.Equal(t, tt.calls, count.calls("/rest/getArtists"))
			assert.Equal(t, tt.calls, count.total(), "an artist page sends getArtists alone")

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, artistRefs(page.Items))
			assert.Equal(t, 3, page.Total)
		})
	}
}

// TestServerArtistsCarryKey covers an artist becoming a listed artist with the source key,
// its ID as its ref, and the album count the index gives.
func TestServerArtistsCarryKey(t *testing.T) {
	t.Parallel()

	server, _ := connected(t, subsonictest.Catalog{Albums: 5, Total: true, OpenSubsonic: false})

	page, err := server.Artists(t.Context(), catalog.ListQuery{Offset: 1, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, []catalog.Artist{
		{Source: serverKey, Ref: "ar1", Name: "Artist 1", Albums: 2},
		{Source: serverKey, Ref: "ar2", Name: "Artist 2", Albums: 1},
	}, page.Items)
}

// TestServerTracks covers pages of every song from an OpenSubsonic server and a page larger
// than one search3 call returns. It also covers the unknown total and the refusals, which send
// nothing.
func TestServerTracks(t *testing.T) {
	t.Parallel()

	// tests lists each track page asked of a server and the search3 calls it should cost.
	tests := []struct {
		// name names the case.
		name string
		// wantErr is the error the page should fail with, or nil.
		wantErr error
		// first and last are the Refs of the first and last tracks on the page, or "" for none.
		first, last string
		// albums is how many albums the server holds, two songs to each.
		albums int
		// query is the page asked for.
		query catalog.ListQuery
		// size is how many tracks the page should hold.
		size int
		// calls is how many search3 calls the page should cost.
		calls int
	}{
		{
			name: "first page", albums: 3, query: catalog.ListQuery{Offset: 0, Limit: 3},
			first: "s0-1", last: "s1-1", size: 3, calls: 1,
		},
		{
			name: "short last page", albums: 3, query: catalog.ListQuery{Offset: 4, Limit: 5},
			first: "s2-1", last: "s2-2", size: 2, calls: 1,
		},
		{name: "past the end", albums: 3, query: catalog.ListQuery{Offset: 9, Limit: 2}, calls: 1},
		{
			name: "page larger than one call", albums: 400, query: catalog.ListQuery{Offset: 100, Limit: 600},
			first: "s50-1", last: "s349-2", size: 600, calls: 2,
		},
		{
			name: "large page that ends early", albums: 260, query: catalog.ListQuery{Offset: 0, Limit: 600},
			first: "s0-1", last: "s259-2", size: 520, calls: 2,
		},
		{
			name: "negative offset", albums: 3, query: catalog.ListQuery{Offset: -1, Limit: 2},
			wantErr: catalog.ErrBadListQuery,
		},
		{name: "empty page", albums: 3, query: catalog.ListQuery{Offset: 0, Limit: 0}, wantErr: catalog.ErrBadListQuery},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := connected(t, subsonictest.Catalog{Albums: tt.albums, Total: true, OpenSubsonic: true})

			page, err := server.Tracks(t.Context(), tt.query)
			assert.Equal(t, tt.calls, count.calls("/rest/search3"))

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Zero(t, count.total(), "a refused page sends nothing")

				return
			}

			require.NoError(t, err)
			require.Len(t, page.Items, tt.size)
			assert.Equal(t, catalog.TotalUnknown, page.Total)

			if tt.size > 0 {
				assert.Equal(t, tt.first, page.Items[0].Ref)
				assert.Equal(t, tt.last, page.Items[tt.size-1].Ref)
			}
		})
	}
}

// TestServerTracksSplitsLargePages covers a page larger than one search3 call returns asking
// for the rest where the first call ended. Every call asks for songs alone. Each track carries
// the source key, its song ID as its ref, and its numbers, genre and format.
func TestServerTracksSplitsLargePages(t *testing.T) {
	t.Parallel()

	server, count := connected(t, subsonictest.Catalog{Albums: 400, Total: true, OpenSubsonic: true})

	page, err := server.Tracks(t.Context(), catalog.ListQuery{Offset: 100, Limit: 600})
	require.NoError(t, err)
	require.Len(t, page.Items, 600)

	sent := count.sent("/rest/search3")
	require.Len(t, sent, 2)

	for i, want := range [][2]string{{"100", "500"}, {"600", "100"}} {
		params, parseErr := url.ParseQuery(sent[i])
		require.NoError(t, parseErr)
		assert.Equal(t, want, [2]string{params.Get("songOffset"), params.Get("songCount")})
		assert.Equal(t, [3]string{`""`, "0", "0"},
			[3]string{params.Get("query"), params.Get("artistCount"), params.Get("albumCount")})
	}

	assert.Equal(t, catalog.Track{
		Source: serverKey, Ref: "s50-1", Title: "Song 50-1", Artist: "Artist 25", Album: "Album 50",
		AlbumRef: "al50", Genre: "Trip Hop", Format: fakeFormat, Gain: fakeGain, Year: 2000, Disc: 1, Number: 1, Duration: time.Minute,
	}, page.Items[0])
}

// TestServerTracksNeedOpenSubsonic covers the ping that decides whether a server can list
// every track. A server without the OpenSubsonic extensions fails with
// source.ErrNoTrackListing without being asked for songs. That error matches
// errors.ErrUnsupported and not source.ErrSignIn. Later calls and calls after Describe reuse
// what a ping found. A failed ping is tried again.
func TestServerTracksNeedOpenSubsonic(t *testing.T) {
	t.Parallel()

	page := catalog.ListQuery{Offset: 0, Limit: 2}

	t.Run("plain Subsonic server", func(t *testing.T) {
		t.Parallel()

		server, count := connected(t, subsonictest.Catalog{Albums: 3, Total: true, OpenSubsonic: false})

		for range 2 {
			_, err := server.Tracks(t.Context(), page)
			require.ErrorIs(t, err, source.ErrNoTrackListing)
			require.ErrorIs(t, err, errors.ErrUnsupported)
			require.NotErrorIs(t, err, source.ErrSignIn)
		}

		assert.Equal(t, 1, count.calls("/rest/ping"), "the first ping's answer is kept")
		assert.Zero(t, count.calls("/rest/search3"), "a plain server is asked for no songs")
	})

	t.Run("after Describe", func(t *testing.T) {
		t.Parallel()

		server, count := connected(t, subsonictest.Catalog{Albums: 3, Total: true, OpenSubsonic: true})

		software, err := server.Describe(t.Context())
		require.NoError(t, err)
		assert.Equal(t, "navidrome", software)

		tracks, err := server.Tracks(t.Context(), page)
		require.NoError(t, err)
		assert.Equal(t, []string{"s0-1", "s0-2"}, trackRefs(tracks.Items))
		assert.Equal(t, 1, count.calls("/rest/ping"), "Describe's ping is reused")
	})

	t.Run("failed ping", func(t *testing.T) {
		t.Parallel()

		server, count := connectedWithKey(t, subsonictest.Catalog{Albums: 3, Total: true, OpenSubsonic: true}, "wrong")

		for range 2 {
			_, err := server.Tracks(t.Context(), page)
			require.ErrorIs(t, err, ErrBadCredentials)
			assert.Nil(t, server.openSubsonic.Load(), "a failed ping records nothing")
		}

		assert.Equal(t, 2, count.calls("/rest/ping"), "a failed ping is tried again")
		assert.Zero(t, count.calls("/rest/search3"))
	})
}

// TestServerListingFailures covers a server that goes away before the listing call failing
// the page with the call's failure, which is not retried.
func TestServerListingFailures(t *testing.T) {
	t.Parallel()

	server, count := connected(t, subsonictest.Catalog{Albums: 3, Total: true, OpenSubsonic: true})
	count.refuse("/rest/search3")
	count.refuse("/rest/getArtists")

	_, err := server.Tracks(t.Context(), catalog.ListQuery{Offset: 0, Limit: 2})
	require.ErrorContains(t, err, "connection refused")
	assert.Equal(t, 1, count.calls("/rest/search3"))

	_, err = server.Artists(t.Context(), catalog.ListQuery{Offset: 0, Limit: 2})
	require.ErrorContains(t, err, "connection refused")
	assert.Equal(t, 1, count.calls("/rest/getArtists"))
}
