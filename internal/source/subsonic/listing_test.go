// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// TestServerTracks covers pages of every song from an OpenSubsonic server and a page larger than
// one search3 call returns. It also covers the unknown total and the refusals, which send nothing.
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

			page, err := server.Tracks(t.Context(), catalog.TrackQuery{Offset: tt.query.Offset, Limit: tt.query.Limit})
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

// TestServerDatedTracks covers the songs listed with when the server added each, which is the
// song's created date.
func TestServerDatedTracks(t *testing.T) {
	t.Parallel()

	server, count := connected(t, subsonictest.Catalog{Albums: 2, Total: true, OpenSubsonic: true})

	page, err := server.DatedTracks(t.Context(), catalog.ListQuery{Offset: 1, Limit: 3})
	require.NoError(t, err)
	assert.Equal(t, catalog.TotalUnknown, page.Total)
	require.Len(t, page.Items, 3)
	assert.Equal(t, 1, count.calls("/rest/search3"))

	// want lists the album and the track number of each song on the page.
	want := [][2]int{{0, 2}, {1, 1}, {1, 2}}

	for i, song := range want {
		assert.Equal(t, fmt.Sprintf("s%d-%d", song[0], song[1]), page.Items[i].Track.Ref)
		assert.Equal(t, serverKey, page.Items[i].Track.Source)
		assert.True(t, subsonictest.CatalogSongAdded(song[0], song[1]).Equal(page.Items[i].Added), "song %d", i)
	}

	_, err = server.DatedTracks(t.Context(), catalog.ListQuery{Offset: 0, Limit: 0})
	require.ErrorIs(t, err, catalog.ErrBadListQuery)
	assert.Equal(t, 1, count.calls("/rest/search3"), "a refused page sends nothing")

	plain, _ := connected(t, subsonictest.Catalog{Albums: 2, Total: true, OpenSubsonic: false})

	_, err = plain.DatedTracks(t.Context(), catalog.ListQuery{Offset: 0, Limit: 3})
	require.ErrorIs(t, err, source.ErrNoTrackListing)
}

// TestServerDatedTracksUnplayable covers a song without an ID, which cannot be played. The dated listing marks
// it in its place, and the listing of playable tracks leaves it out and counts it as skipped.
func TestServerDatedTracksUnplayable(t *testing.T) {
	t.Parallel()

	client := sourceOf(t, subsonictest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
		subsonictest.WriteReply(w, "searchResult3", map[string]any{
			"song": []map[string]any{{"id": "s1"}, {"id": ""}, {"id": "s2"}},
		})
	})).client
	server := &server{client: client, key: serverKey}
	server.openSubsonic.Store(new(true))

	dated, err := server.DatedTracks(t.Context(), catalog.ListQuery{Offset: 0, Limit: 10})
	require.NoError(t, err)
	require.Len(t, dated.Items, 3)

	for i, unplayable := range []bool{false, true, false} {
		assert.Equal(t, unplayable, dated.Items[i].Unplayable, "song %d", i)
	}

	tracks, err := server.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 10, Sort: catalog.TrackArtist})
	require.NoError(t, err)
	assert.Equal(t, []string{"s1", "s2"}, trackRefs(tracks.Items))
	assert.Equal(t, 1, tracks.Skipped)
}

// TestServerTracksSplitsLargePages covers a page larger than one search3 call returns asking for
// the rest where the first call ended. Every call requests songs alone, and each track has the
// source key, its song ID as its ref, and its numbers, genre, and format.
func TestServerTracksSplitsLargePages(t *testing.T) {
	t.Parallel()

	server, count := connected(t, subsonictest.Catalog{Albums: 400, Total: true, OpenSubsonic: true})

	page, err := server.Tracks(t.Context(), catalog.TrackQuery{Offset: 100, Limit: 600})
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

// TestServerAnswersFromMemory covers what a plain Subsonic server's source lists without a request. That is
// the track listing the server lacks, a page of the artist index it keeps, and the decades. The status is
// unchecked until the check connects the server.
func TestServerAnswersFromMemory(t *testing.T) {
	t.Parallel()

	server, _ := connected(t, subsonictest.Catalog{Albums: 3, Total: true, OpenSubsonic: false})

	_, err := server.Describe(t.Context())
	require.NoError(t, err)

	_, err = server.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 1})
	require.NoError(t, err)

	conn := accounts.Served(new(accounts.Account), "Subsonic", nil, server, nil)

	_, err = conn.Tracks.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 1})
	require.ErrorIs(t, err, source.ErrNoTrackListing)

	_, err = conn.Artists.Artists(t.Context(), catalog.ArtistQuery{Offset: 1, Limit: 1})
	require.NoError(t, err)

	_, err = conn.Decades(t.Context())
	require.NoError(t, err)
	assert.Equal(t, source.StatusUnchecked, conn.ServiceStatus())

	require.NoError(t, conn.Check(t.Context()))
	assert.Equal(t, source.StatusConnected, conn.ServiceStatus())
}

// TestServerMissingAlbum covers an album the server does not have, such as one deleted since it was listed.
// The lack of one album leaves the server's status as the check set it.
func TestServerMissingAlbum(t *testing.T) {
	t.Parallel()

	server, _ := connected(t, subsonictest.Catalog{Albums: 1, Total: true, OpenSubsonic: true})
	conn := accounts.Served(new(accounts.Account), "Subsonic", nil, server, nil)

	require.NoError(t, conn.Check(t.Context()))

	_, err := conn.Browser.AlbumTracks(t.Context(), "gone")
	require.ErrorIs(t, err, api.ErrNotFound)
	assert.Equal(t, source.StatusConnected, conn.ServiceStatus())
}

// TestServerTracksNeedOpenSubsonic covers the ping that tells whether a server can list every
// track.
//
// A server without the OpenSubsonic extensions fails with source.ErrNoTrackListing without being
// asked for songs, an error that matches errors.ErrUnsupported and not source.ErrSignIn. Later
// calls and calls after Describe reuse what a ping found, and a failed ping is tried again.
func TestServerTracksNeedOpenSubsonic(t *testing.T) {
	t.Parallel()

	page := catalog.TrackQuery{Offset: 0, Limit: 2}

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
			require.ErrorIs(t, err, signin.ErrRefused)
			require.EqualError(t, err, "ping: server error 40: Wrong username or password")
			assert.Nil(t, server.openSubsonic.Load(), "a failed ping records nothing")
		}

		assert.Equal(t, 2, count.calls("/rest/ping"), "a failed ping is tried again")
		assert.Zero(t, count.calls("/rest/search3"))
	})
}
