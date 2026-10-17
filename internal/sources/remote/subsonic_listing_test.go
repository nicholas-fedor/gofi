// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// TestSubsonicArtists covers pages cut from the whole index one getArtists call returns, in the
// server's order across its index groups, with the index's size as the total, and the refusals,
// which send nothing.
func TestSubsonicArtists(t *testing.T) {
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
		query sources.ListQuery
		// calls is how many getArtists calls the page should cost.
		calls int
	}{
		{name: "first page", query: sources.ListQuery{Offset: 0, Limit: 2}, want: []string{"ar0", "ar1"}, calls: 1},
		{
			name: "page across index groups", query: sources.ListQuery{Offset: 1, Limit: 2},
			want: []string{"ar1", "ar2"}, calls: 1,
		},
		{name: "short last page", query: sources.ListQuery{Offset: 2, Limit: 2}, want: []string{"ar2"}, calls: 1},
		{name: "past the end", query: sources.ListQuery{Offset: 5, Limit: 2}, want: []string{}, calls: 1},
		{name: "negative offset", query: sources.ListQuery{Offset: -1, Limit: 2}, wantErr: sources.ErrBadListQuery},
		{name: "empty page", query: sources.ListQuery{Offset: 0, Limit: 0}, wantErr: sources.ErrBadListQuery},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := subsonicBrowser(t, subsonicCatalog{albums: 5, total: true, openSubsonic: true})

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

// TestSubsonicArtistsCarryKey covers an artist becoming a listed artist with the source key,
// its ID as its ref, and the album count the index gives.
func TestSubsonicArtistsCarryKey(t *testing.T) {
	t.Parallel()

	server, _ := subsonicBrowser(t, subsonicCatalog{albums: 5, total: true, openSubsonic: false})

	page, err := server.Artists(t.Context(), sources.ListQuery{Offset: 1, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, []sources.Artist{
		{Source: subsonicKey, Ref: "ar1", Name: "Artist 1", Albums: 2},
		{Source: subsonicKey, Ref: "ar2", Name: "Artist 2", Albums: 1},
	}, page.Items)
}

// TestSubsonicTracks covers pages of every song from an OpenSubsonic server, a page larger than
// one search3 call returns, the unknown total, and the refusals, which send nothing.
func TestSubsonicTracks(t *testing.T) {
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
		query sources.ListQuery
		// size is how many tracks the page should hold.
		size int
		// calls is how many search3 calls the page should cost.
		calls int
	}{
		{
			name: "first page", albums: 3, query: sources.ListQuery{Offset: 0, Limit: 3},
			first: "s0-1", last: "s1-1", size: 3, calls: 1,
		},
		{
			name: "short last page", albums: 3, query: sources.ListQuery{Offset: 4, Limit: 5},
			first: "s2-1", last: "s2-2", size: 2, calls: 1,
		},
		{name: "past the end", albums: 3, query: sources.ListQuery{Offset: 9, Limit: 2}, calls: 1},
		{
			name: "page larger than one call", albums: 400, query: sources.ListQuery{Offset: 100, Limit: 600},
			first: "s50-1", last: "s349-2", size: 600, calls: 2,
		},
		{
			name: "large page that ends early", albums: 260, query: sources.ListQuery{Offset: 0, Limit: 600},
			first: "s0-1", last: "s259-2", size: 520, calls: 2,
		},
		{
			name: "negative offset", albums: 3, query: sources.ListQuery{Offset: -1, Limit: 2},
			wantErr: sources.ErrBadListQuery,
		},
		{name: "empty page", albums: 3, query: sources.ListQuery{Offset: 0, Limit: 0}, wantErr: sources.ErrBadListQuery},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := subsonicBrowser(t, subsonicCatalog{albums: tt.albums, total: true, openSubsonic: true})

			page, err := server.Tracks(t.Context(), tt.query)
			assert.Equal(t, tt.calls, count.calls("/rest/search3"))

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Zero(t, count.total(), "a refused page sends nothing")

				return
			}

			require.NoError(t, err)
			require.Len(t, page.Items, tt.size)
			assert.Equal(t, sources.TotalUnknown, page.Total)

			if tt.size > 0 {
				assert.Equal(t, tt.first, page.Items[0].Ref)
				assert.Equal(t, tt.last, page.Items[tt.size-1].Ref)
			}
		})
	}
}

// TestSubsonicTracksSplitsLargePages covers a page larger than one search3 call returns asking
// for the rest where the first call ended, every call asking for songs alone, and each track
// carrying the source key, its song ID as its ref, and its numbers, genre and format.
func TestSubsonicTracksSplitsLargePages(t *testing.T) {
	t.Parallel()

	server, count := subsonicBrowser(t, subsonicCatalog{albums: 400, total: true, openSubsonic: true})

	page, err := server.Tracks(t.Context(), sources.ListQuery{Offset: 100, Limit: 600})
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

	assert.Equal(t, sources.Track{
		Source: subsonicKey, Ref: "s50-1", Title: "Song 50-1", Artist: "Artist 25", Album: "Album 50",
		AlbumRef: "al50", Genre: "Trip Hop", Format: subsonicFormat, Gain: subsonicGain, Year: 2000, Disc: 1, Number: 1, Duration: time.Minute,
	}, page.Items[0])
}

// TestSubsonicTracksNeedOpenSubsonic covers the ping that decides whether a server can list
// every track. A server without the OpenSubsonic extensions fails with sources.ErrNoTrackListing, which
// matches errors.ErrUnsupported and not sources.ErrSignIn, without being asked for songs. Later calls,
// and calls after Describe, reuse what a ping found, and a failed ping is tried again.
func TestSubsonicTracksNeedOpenSubsonic(t *testing.T) {
	t.Parallel()

	page := sources.ListQuery{Offset: 0, Limit: 2}

	t.Run("plain Subsonic server", func(t *testing.T) {
		t.Parallel()

		server, count := subsonicBrowser(t, subsonicCatalog{albums: 3, total: true, openSubsonic: false})

		for range 2 {
			_, err := server.Tracks(t.Context(), page)
			require.ErrorIs(t, err, sources.ErrNoTrackListing)
			require.ErrorIs(t, err, errors.ErrUnsupported)
			require.NotErrorIs(t, err, sources.ErrSignIn)
		}

		assert.Equal(t, 1, count.calls("/rest/ping"), "the first ping's answer is kept")
		assert.Zero(t, count.calls("/rest/search3"), "a plain server is asked for no songs")
	})

	t.Run("after Describe", func(t *testing.T) {
		t.Parallel()

		server, count := subsonicBrowser(t, subsonicCatalog{albums: 3, total: true, openSubsonic: true})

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

		server, count := subsonicBrowserWithKey(t, subsonicCatalog{albums: 3, total: true, openSubsonic: true}, "wrong")

		for range 2 {
			_, err := server.Tracks(t.Context(), page)
			require.ErrorIs(t, err, subsonic.ErrBadCredentials)
			assert.Nil(t, server.openSubsonic.Load(), "a failed ping records nothing")
		}

		assert.Equal(t, 2, count.calls("/rest/ping"), "a failed ping is tried again")
		assert.Zero(t, count.calls("/rest/search3"))
	})
}

// TestSubsonicListingFailures covers a server that goes away before the listing call failing
// the page with the call's failure, which is not retried.
func TestSubsonicListingFailures(t *testing.T) {
	t.Parallel()

	server, count := subsonicBrowser(t, subsonicCatalog{albums: 3, total: true, openSubsonic: true})
	count.refuse("/rest/search3")
	count.refuse("/rest/getArtists")

	_, err := server.Tracks(t.Context(), sources.ListQuery{Offset: 0, Limit: 2})
	require.ErrorContains(t, err, "connection refused")
	assert.Equal(t, 1, count.calls("/rest/search3"))

	_, err = server.Artists(t.Context(), sources.ListQuery{Offset: 0, Limit: 2})
	require.ErrorContains(t, err, "connection refused")
	assert.Equal(t, 1, count.calls("/rest/getArtists"))
}
