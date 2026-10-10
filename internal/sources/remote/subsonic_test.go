// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// TestSubsonicAlbums covers pages of the newest albums with and without the total Navidrome
// sends, a page larger than one getAlbumList2 call returns, an artist's albums cut from one
// getArtist call, and the refusals, with the calls each costs the server.
func TestSubsonicAlbums(t *testing.T) {
	t.Parallel()

	// tests lists each album page asked of a server and the calls it should cost.
	tests := []struct {
		// name names the case.
		name string
		// catalog is what the server holds.
		catalog subsonicCatalog
		// query is the page asked for.
		query sources.AlbumQuery
		// wantErr is the error the page should fail with, or nil.
		wantErr error
		// want are the Refs of the albums on the page.
		want []string
		// total is the listing's total the page should report.
		total int
		// lists is how many getAlbumList2 calls the page should cost.
		lists int
		// artists is how many getArtist calls the page should cost.
		artists int
	}{
		{
			name: "first page", catalog: subsonicCatalog{albums: 5, total: true},
			query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: 2}, want: []string{"al0", "al1"}, total: 5, lists: 1,
		},
		{
			name: "short last page", catalog: subsonicCatalog{albums: 5, total: true},
			query: sources.AlbumQuery{Artist: "", Offset: 4, Limit: 2}, want: []string{"al4"}, total: 5, lists: 1,
		},
		{
			name: "past the end", catalog: subsonicCatalog{albums: 5, total: true},
			query: sources.AlbumQuery{Artist: "", Offset: 9, Limit: 2}, want: []string{}, total: 5, lists: 1,
		},
		{
			name: "no total from the server", catalog: subsonicCatalog{albums: 5, total: false},
			query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: 2}, want: []string{"al0", "al1"},
			total: sources.TotalUnknown, lists: 1,
		},
		{
			name: "page larger than one call", catalog: subsonicCatalog{albums: 700, total: true},
			query: sources.AlbumQuery{Artist: "", Offset: 100, Limit: 600}, want: numbered("al", 100, 700), total: 700,
			lists: 2,
		},
		{
			name: "large page that ends early", catalog: subsonicCatalog{albums: 520, total: true},
			query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: 600}, want: numbered("al", 0, 520), total: 520,
			lists: 2,
		},
		{
			name: "artist's albums", catalog: subsonicCatalog{albums: 5, total: true},
			query: sources.AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10}, want: []string{"al2", "al3"}, total: 2,
			artists: 1,
		},
		{
			name: "page of an artist's albums", catalog: subsonicCatalog{albums: 5, total: true},
			query: sources.AlbumQuery{Artist: "ar1", Offset: 1, Limit: 1}, want: []string{"al3"}, total: 2, artists: 1,
		},
		{
			name: "past an artist's albums", catalog: subsonicCatalog{albums: 5, total: true},
			query: sources.AlbumQuery{Artist: "ar2", Offset: 1, Limit: 1}, want: []string{}, total: 1, artists: 1,
		},
		{
			name: "unknown artist", catalog: subsonicCatalog{albums: 5, total: true},
			query: sources.AlbumQuery{Artist: "ar9", Offset: 0, Limit: 1}, wantErr: subsonic.ErrNotFound, artists: 1,
		},
		{
			name: "negative offset", catalog: subsonicCatalog{albums: 5, total: true},
			query: sources.AlbumQuery{Artist: "", Offset: -1, Limit: 2}, wantErr: ErrBadAlbumQuery,
		},
		{
			name: "empty page", catalog: subsonicCatalog{albums: 5, total: true},
			query: sources.AlbumQuery{Artist: "ar1", Offset: 0, Limit: 0}, wantErr: ErrBadAlbumQuery,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := subsonicBrowser(t, tt.catalog)

			page, err := server.Albums(t.Context(), tt.query)
			assert.Equal(t, tt.lists, count.calls("/rest/getAlbumList2"))
			assert.Equal(t, tt.artists, count.calls("/rest/getArtist"))

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, refs(page.Items))
			assert.Equal(t, tt.total, page.Total)
		})
	}
}

// TestSubsonicAlbumsSplitsLargePages covers a page larger than one getAlbumList2 call returns
// asking for the rest where the first call ended, and each album carrying the source key, its
// genre and when the server added it.
func TestSubsonicAlbumsSplitsLargePages(t *testing.T) {
	t.Parallel()

	server, count := subsonicBrowser(t, subsonicCatalog{albums: 700, total: true})

	page, err := server.Albums(t.Context(), sources.AlbumQuery{Artist: "", Offset: 100, Limit: 600})
	require.NoError(t, err)
	require.Len(t, page.Items, 600)

	sent := count.sent("/rest/getAlbumList2")
	require.Len(t, sent, 2)

	first, err := url.ParseQuery(sent[0])
	require.NoError(t, err)
	assert.Equal(t, []string{"100", "500"}, []string{first.Get("offset"), first.Get("size")})

	second, err := url.ParseQuery(sent[1])
	require.NoError(t, err)
	assert.Equal(t, []string{"600", "100"}, []string{second.Get("offset"), second.Get("size")})

	assert.Equal(t, sources.Album{
		Source: subsonicKey, Ref: "al100", Title: "Album 100", Artist: "Artist 50", Genre: "Trip Hop",
		Added: subsonicAdded, Year: 2000, Tracks: 2, Duration: 2 * time.Minute,
	}, page.Items[0])
}

// TestSubsonicAlbumTracks covers an album's songs becoming tracks keyed by song ID and carrying
// the source key, their disc and track numbers, genre and format, and an album the server does
// not have.
func TestSubsonicAlbumTracks(t *testing.T) {
	t.Parallel()

	server, count := subsonicBrowser(t, subsonicCatalog{albums: 3, total: true})

	tracks, err := server.AlbumTracks(t.Context(), "al1")
	require.NoError(t, err)
	assert.Equal(t, []sources.Track{
		{
			Source: subsonicKey, Ref: "s1-1", Title: "Song 1-1", Artist: "Artist 0", Album: "Album 1",
			Genre: "Trip Hop", Format: subsonicFormat, Year: 2000, Disc: 1, Number: 1, Duration: time.Minute,
		},
		{
			Source: subsonicKey, Ref: "s1-2", Title: "Song 1-2", Artist: "Artist 0", Album: "Album 1",
			Genre: "Trip Hop", Format: subsonicFormat, Year: 2000, Disc: 1, Number: 2, Duration: time.Minute,
		},
	}, tracks)
	assert.Equal(t, 1, count.calls("/rest/getAlbum"))

	_, err = server.AlbumTracks(t.Context(), "al9")
	require.ErrorIs(t, err, subsonic.ErrNotFound)
}

// TestSubsonicSearch covers one search3 call asking for limit of each kind, the matches carrying
// the source key, and blank queries and empty limits sending nothing.
func TestSubsonicSearch(t *testing.T) {
	t.Parallel()

	// tests lists each search and how many search3 calls it should cost.
	tests := []struct {
		// name names the case.
		name string
		// query is the search text.
		query string
		// want are the matches.
		want sources.Results
		// limit is the most matches of each kind.
		limit int
		// calls is how many search3 calls the search should cost.
		calls int
	}{
		{
			name: "every kind", query: "1", limit: 2, calls: 1,
			want: sources.Results{
				Artists: []sources.Artist{{Source: subsonicKey, Ref: "ar1", Name: "Artist 1", Albums: 2}},
				Albums: []sources.Album{{
					Source: subsonicKey, Ref: "al1", Title: "Album 1", Artist: "Artist 0", Genre: "Trip Hop",
					Added: subsonicAdded, Year: 2000, Tracks: 2, Duration: 2 * time.Minute,
				}},
				Tracks: []sources.Track{
					{
						Source: subsonicKey, Ref: "s0-1", Title: "Song 0-1", Artist: "Artist 0", Album: "Album 0",
						Genre: "Trip Hop", Format: subsonicFormat, Year: 2000, Disc: 1, Number: 1,
						Duration: time.Minute,
					},
					{
						Source: subsonicKey, Ref: "s1-1", Title: "Song 1-1", Artist: "Artist 0", Album: "Album 1",
						Genre: "Trip Hop", Format: subsonicFormat, Year: 2000, Disc: 1, Number: 1,
						Duration: time.Minute,
					},
				},
			},
		},
		{
			name: "no match", query: "zebra", limit: 5, calls: 1,
			want: sources.Results{Artists: []sources.Artist{}, Albums: []sources.Album{}, Tracks: []sources.Track{}},
		},
		{
			name: "blank query", query: "  ", limit: 5, calls: 0,
			want: sources.Results{Artists: []sources.Artist{}, Albums: []sources.Album{}, Tracks: []sources.Track{}},
		},
		{
			name: "no limit", query: "1", limit: 0, calls: 0,
			want: sources.Results{Artists: []sources.Artist{}, Albums: []sources.Album{}, Tracks: []sources.Track{}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := subsonicBrowser(t, subsonicCatalog{albums: 3, total: true})

			results, err := server.Search(t.Context(), tt.query, tt.limit)
			require.NoError(t, err)
			assert.Equal(t, tt.want, results)
			assert.Equal(t, tt.calls, count.calls("/rest/search3"))

			limit := strconv.Itoa(tt.limit)

			for _, sent := range count.sent("/rest/search3") {
				params, parseErr := url.ParseQuery(sent)
				require.NoError(t, parseErr)
				assert.Equal(t, []string{limit, limit, limit},
					[]string{params.Get("artistCount"), params.Get("albumCount"), params.Get("songCount")})
			}
		})
	}
}

// TestSubsonicSearchFailure covers a server that refuses the credentials failing the search.
func TestSubsonicSearchFailure(t *testing.T) {
	t.Parallel()

	fake := httptest.NewServer(http.HandlerFunc(subsonicCatalog{albums: 1, total: true}.serve))
	t.Cleanup(fake.Close)

	acct := accounts.Account{Kind: KindSubsonic, Name: "attic", URL: fake.URL, ID: 3}

	server, err := newSubsonicServer(&acct, map[string]secrets.Secret{"apikey": secrets.New("wrong")}, fake.Client())
	require.NoError(t, err)
	assert.Equal(t, "subsonic:3", server.key, "a server that has not said what it runs is keyed by its kind")

	_, err = server.Search(t.Context(), "album", 5)
	require.ErrorIs(t, err, subsonic.ErrBadCredentials)

	_, err = server.Albums(t.Context(), sources.AlbumQuery{Artist: "", Offset: 0, Limit: 5})
	require.ErrorIs(t, err, subsonic.ErrBadCredentials)
}

// TestSubsonicServerTrack covers a song without an ID being left out, since it cannot be
// opened.
func TestSubsonicServerTrack(t *testing.T) {
	t.Parallel()

	server := &subsonicServer{client: nil, key: subsonicKey}

	track, ok := server.track(&subsonic.Song{ID: "s1", Title: "Teardrop"})
	assert.True(t, ok)
	assert.Equal(t, "s1", track.Ref)

	_, ok = server.track(&subsonic.Song{ID: "", Title: "Teardrop"})
	assert.False(t, ok)
}
