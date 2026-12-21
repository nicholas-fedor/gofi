// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"net/http"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
)

// barrier holds requests until a set number of them have arrived, which proves that they were all
// in flight at once.
type barrier struct {
	// all is closed once every request has arrived.
	all chan struct{}
	// arrived counts the requests so far.
	arrived atomic.Int32
	// want is how many requests to wait for.
	want int32
}

// The lookups of a search, by the kind of match each one finds.
const (
	// kindArtists finds album artists.
	kindArtists = "artists"
	// kindAlbums finds albums.
	kindAlbums = "albums"
	// kindTracks finds tracks.
	kindTracks = "tracks"
)

// hangGuard bounds the waits that only a broken search would leave hanging, so such a search fails
// the test instead of stalling it.
const hangGuard = 10 * time.Second

// newBarrier returns a barrier for a count of requests.
//
// Parameters:
//   - want: how many requests to wait for.
//
// Returns:
//   - *barrier: the barrier.
func newBarrier(want int32) *barrier {
	return &barrier{all: make(chan struct{}), arrived: atomic.Int32{}, want: want}
}

// wait counts r and holds it until every request has arrived or r is canceled.
//
// Parameters:
//   - r: the request.
//
// Returns:
//   - bool: true once every request has arrived, or false when r was canceled first.
func (b *barrier) wait(r *http.Request) bool {
	if b.arrived.Add(1) == b.want {
		close(b.all)
	}

	select {
	case <-b.all:
		return true
	case <-r.Context().Done():
		return false
	}
}

// searchKind names the lookup a search request belongs to, from its path and item type.
//
// Parameters:
//   - r: the request.
//
// Returns:
//   - string: "artists", "albums", "tracks", or "unknown".
func searchKind(r *http.Request) string {
	switch {
	case r.URL.Path == "/Artists/AlbumArtists":
		return kindArtists
	case r.URL.Path == "/Items" && r.URL.Query().Get("IncludeItemTypes") == typeAlbum:
		return kindAlbums
	case r.URL.Path == "/Items" && r.URL.Query().Get("IncludeItemTypes") == typeAudio:
		return kindTracks
	default:
		return "unknown"
	}
}

// next returns the next value ch delivers, failing the test when none arrives within 10
// seconds.
//
// Parameters:
//   - t: the test.
//   - ch: the channel.
//
// Returns:
//   - T: the value.
func next[T any](t *testing.T, ch <-chan T) T {
	t.Helper()

	select {
	case value := <-ch:
		return value
	case <-time.After(hangGuard):
		require.FailNow(t, "nothing arrived in time")

		var zero T

		return zero
	}
}

// TestSearch covers a search sending one request per kind of match.
//
// All three are in flight at once. Each request has the trimmed search text, the limit, and the
// parameters that turn off the total count, the images, and the user data. The search returns each
// kind's matches in their own slice.
func TestSearch(t *testing.T) {
	t.Parallel()

	gate := newBarrier(3)

	server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		if !gate.wait(r) {
			return
		}

		query := r.URL.Query()

		assert.Equal(t, jellyfintest.CatalogUserID, query.Get("userId"))
		assert.Equal(t, "angel", query.Get("searchTerm"))
		assert.Equal(t, "5", query.Get("Limit"))
		assert.Equal(t, "false", query.Get("EnableTotalRecordCount"))
		assert.Equal(t, "false", query.Get("EnableImages"))
		assert.Equal(t, "false", query.Get("EnableUserData"))

		switch searchKind(r) {
		case kindArtists:
			assert.False(t, query.Has("Recursive"))
			writeJSON(w, `{"Items":[{"Name":"Angel Olsen","Id":"ar5","Type":"MusicArtist"}],
				"TotalRecordCount":0}`)
		case kindAlbums:
			assert.Equal(t, "true", query.Get("Recursive"))
			assert.Equal(t, "Genres,DateCreated,SortName", query.Get("Fields"))
			writeJSON(w, `{"Items":[{"Name":"Angel Dust","Id":"al9","Type":"MusicAlbum",
				"AlbumArtists":[{"Name":"Faith No More","Id":"ar6"}]}]}`)
		case kindTracks:
			assert.Equal(t, "true", query.Get("Recursive"))
			assert.Equal(t, "Genres,MediaStreams", query.Get("Fields"))
			writeJSON(w, `{"Items":[{"Name":"Angel","Id":"s1","Type":"Audio"},
				{"Name":"Angel Eyes","Id":"s8","Type":"Audio"}]}`)
		default:
			assert.Fail(t, "unexpected request", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})

	ctx, cancel := context.WithTimeout(t.Context(), hangGuard)
	defer cancel()

	artists, albums, tracks, err := newClient(t, server, jellyfintest.ServerToken).SearchWithin(ctx, jellyfintest.CatalogUserID, "  angel ", everyKind(5))
	require.NoError(t, err)
	assert.Equal(t, []string{"ar5"}, ids(artists))
	assert.Equal(t, []string{"al9"}, ids(albums))
	assert.Equal(t, []string{"s1", "s8"}, ids(tracks))
	require.Len(t, albums, 1)
	assert.Equal(t, []NameID{{ID: "ar6", Name: "Faith No More"}}, albums[0].AlbumArtists)
}

// TestSearchFailure covers one request failing while the other two are in flight.
//
// The search returns that failure, with its kind. It cancels the other two rather than waiting for
// them, and their cancellations stay out of the error. A caller then never mistakes the failure for
// its own cancellation.
func TestSearchFailure(t *testing.T) {
	t.Parallel()

	// tests lists which of the three requests fails, and how.
	tests := []struct {
		// want is the error the search should wrap.
		want error
		// failing is the kind of the request that fails, and the name of the case.
		failing string
		// status is the HTTP status the failing request gets.
		status int
	}{
		{want: errBadResponse, failing: kindArtists, status: http.StatusInternalServerError},
		{want: errBadCredentials, failing: kindAlbums, status: http.StatusUnauthorized},
		{want: ErrNotFound, failing: kindTracks, status: http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.failing, func(t *testing.T) {
			t.Parallel()

			gate := newBarrier(3)
			// One slot for each request the failure cancels, so no handler waits on the test.
			canceled := make(chan string, 2)

			server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				if !gate.wait(r) {
					return
				}

				kind := searchKind(r)
				if kind == tt.failing {
					w.WriteHeader(tt.status)

					return
				}

				<-r.Context().Done()

				canceled <- kind
			})

			ctx, cancel := context.WithTimeout(t.Context(), hangGuard)
			defer cancel()

			artists, albums, tracks, err := newClient(t, server, jellyfintest.ServerToken).SearchWithin(ctx, jellyfintest.CatalogUserID, "angel", everyKind(5))
			require.ErrorIs(t, err, tt.want)
			require.ErrorContains(t, err, "search "+tt.failing+": ")
			require.NotErrorIs(t, err, context.Canceled)
			assert.NotContains(t, err.Error(), jellyfintest.ServerToken)
			assert.Nil(t, artists)
			assert.Nil(t, albums)
			assert.Nil(t, tracks)

			others := slices.DeleteFunc([]string{kindArtists, kindAlbums, kindTracks}, func(kind string) bool {
				return kind == tt.failing
			})
			assert.ElementsMatch(t, others, []string{next(t, canceled), next(t, canceled)})
		})
	}
}

// TestSearchCanceled covers the caller canceling a search while all three requests are in
// flight. The search returns the cancellation, and none of the requests is left running.
func TestSearchCanceled(t *testing.T) {
	t.Parallel()

	gate := newBarrier(3)
	// One slot for each request, so no handler waits on the test.
	canceled := make(chan string, 3)

	server := jellyfintest.NewServer(t, func(_ http.ResponseWriter, r *http.Request) {
		if gate.wait(r) {
			<-r.Context().Done()

			canceled <- searchKind(r)
		}
	})
	client := newClient(t, server, jellyfintest.ServerToken)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	// The search runs on its own goroutine, which never touches t, so the test can cancel it once
	// every request is in flight.
	done := make(chan error, 1)

	go func() {
		_, _, _, err := client.SearchWithin(ctx, jellyfintest.CatalogUserID, "angel", everyKind(5))
		done <- err
	}()

	next(t, gate.all)
	cancel()

	err := next(t, done)
	require.ErrorIs(t, err, context.Canceled)
	require.ErrorContains(t, err, "search ")

	assert.ElementsMatch(t, []string{kindArtists, kindAlbums, kindTracks},
		[]string{next(t, canceled), next(t, canceled), next(t, canceled)})
}

// TestSearchEnded covers a search started under a context that has already ended, which returns the
// context's error at once.
func TestSearchEnded(t *testing.T) {
	t.Parallel()

	// tests lists each way the context has ended before the search starts.
	tests := []struct {
		// want is the error the search should return.
		want error
		// end derives the ended context from parent.
		end func(parent context.Context) (context.Context, context.CancelFunc)
		// name names the case.
		name string
	}{
		{
			want: context.Canceled, name: "canceled",
			end: func(parent context.Context) (context.Context, context.CancelFunc) {
				ctx, cancel := context.WithCancel(parent)
				cancel()

				return ctx, cancel
			},
		},
		{
			want: context.DeadlineExceeded, name: "deadline passed",
			end: func(parent context.Context) (context.Context, context.CancelFunc) {
				return context.WithDeadline(parent, time.Unix(0, 0))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := jellyfintest.NewServer(t, answerEmptyRequest)

			ctx, cancel := tt.end(t.Context())
			defer cancel()

			artists, albums, tracks, err := newClient(t, server, jellyfintest.ServerToken).SearchWithin(ctx, jellyfintest.CatalogUserID, "angel", everyKind(5))
			require.ErrorIs(t, err, tt.want)
			assert.Nil(t, artists)
			assert.Nil(t, albums)
			assert.Nil(t, tracks)
		})
	}
}

// TestSearchNothing covers searches that cannot match anything. A blank query, and a limit of zero
// or less, return no matches and send no request.
func TestSearchNothing(t *testing.T) {
	t.Parallel()

	// tests lists each query and limit that cannot match anything.
	tests := []struct {
		// name names the case.
		name string
		// query is the search text.
		query string
		// limit is the most matches of each kind.
		limit int
	}{
		{name: "empty query", query: "", limit: 5},
		{name: "blank query", query: " \t ", limit: 5},
		{name: "zero limit", query: "angel", limit: 0},
		{name: "negative limit", query: "angel", limit: -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var calls atomic.Int32

			server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				answerEmptyRequest(w, r)
			})

			artists, albums, tracks, err := newClient(t, server, jellyfintest.ServerToken).SearchWithin(
				t.Context(), jellyfintest.CatalogUserID, tt.query, everyKind(tt.limit),
			)
			require.NoError(t, err)
			assert.Nil(t, artists)
			assert.Nil(t, albums)
			assert.Nil(t, tracks)
			assert.Zero(t, calls.Load())
		})
	}
}

// TestSearchWithin covers a limit of zero skipping its kind, such as in a search of albums, which
// sends the album request alone, with its own limit.
func TestSearchWithin(t *testing.T) {
	t.Parallel()

	asked := make(chan string, 1) // The one request the search sends.
	server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		asked <- searchKind(r) + " " + r.URL.Query().Get("Limit")

		writeJSON(w, `{"Items":[{"Name":"Angel Dust","Id":"al9","Type":"MusicAlbum"}]}`)
	})

	limits := Limits{Artists: 0, Albums: 7, Tracks: 0}
	artists, albums, tracks, err := newClient(t, server, jellyfintest.ServerToken).SearchWithin(t.Context(), jellyfintest.CatalogUserID, "angel", limits)
	require.NoError(t, err)
	assert.Equal(t, []string{"al9"}, ids(albums))
	assert.Nil(t, artists)
	assert.Nil(t, tracks)
	assert.Equal(t, kindAlbums+" 7", <-asked)
}

// answerEmptyRequest answers any request with an empty listing.
//
// Parameters:
//   - w: the response.
//   - _: the request.
func answerEmptyRequest(w http.ResponseWriter, _ *http.Request) {
	answerEmpty(w)
}

// TestSearchWithinCuts covers a server that ignores the limit, whose matches past it are dropped.
func TestSearchWithinCuts(t *testing.T) {
	t.Parallel()

	server := jellyfintest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, `{"Items":[{"Name":"A","Id":"al1","Type":"MusicAlbum"},`+
			`{"Name":"B","Id":"al2","Type":"MusicAlbum"},{"Name":"C","Id":"al3","Type":"MusicAlbum"}]}`)
	})

	limits := Limits{Artists: 0, Albums: 2, Tracks: 0}
	_, albums, _, err := newClient(t, server, jellyfintest.ServerToken).SearchWithin(t.Context(), jellyfintest.CatalogUserID, "a", limits)
	require.NoError(t, err)
	assert.Equal(t, []string{"al1", "al2"}, ids(albums))
}

// everyKind returns the same limit for every kind of match.
//
// Parameters:
//   - limit: the most matches of each kind.
//
// Returns:
//   - Limits: the limits.
func everyKind(limit int) Limits {
	return Limits{Artists: limit, Albums: limit, Tracks: limit}
}
