// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
)

// TestJellyfinTrack covers an audio item becoming a listed track with its album item's ID as its
// album ref, joining several artists and falling back to the album artist, naming its codec from its container when it has no streams,
// and an item without an ID, which cannot play.
func TestJellyfinTrack(t *testing.T) {
	t.Parallel()

	server := &jellyfinServer{client: nil, userID: jellyfinUser, key: jellyfinKey}
	item := jellyfin.Item{
		ID: "j1", Name: "Teardrop", Album: "Mezzanine", AlbumID: "j7", AlbumArtist: "Massive Attack", Container: "mp3",
		Artists: []string{"Massive Attack", "Elizabeth Fraser"}, RunTimeTicks: 3290000000, IndexNumber: 3,
		ParentIndexNumber: 1, ProductionYear: 1998,
	}

	track, ok := server.track(&item)
	require.True(t, ok)
	assert.Equal(t, sources.Track{
		Source: jellyfinKey, Ref: "j1", Title: "Teardrop", Artist: "Massive Attack, Elizabeth Fraser",
		Album: "Mezzanine", AlbumRef: "j7", Format: playback.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0},
		Year: 1998, Disc: 1,
		Number: 3, Duration: 329 * time.Second,
	}, track)

	item.Artists = nil
	track, _ = server.track(&item)
	assert.Equal(t, "Massive Attack", track.Artist)

	item.NormalizationGain = new(-4.25)
	track, _ = server.track(&item)
	assert.Equal(t, playback.Gain{TrackGain: -4.25, TrackGainKnown: true}, track.Gain,
		"a server without album gains gives the track gain alone")

	item.ID = ""
	_, ok = server.track(&item)
	assert.False(t, ok)
}

// TestNewJellyfinServer covers a server built from complete details, and the refusals for
// missing details or a bad URL.
func TestNewJellyfinServer(t *testing.T) {
	t.Parallel()

	acct := accounts.Account{
		Kind: KindJellyfin, Name: "den", URL: "https://jf.example",
		Extra: map[string]string{ExtraJellyfinUser: "u1", ExtraJellyfinDevice: "d1"},
	}
	fields := map[string]secrets.Secret{FieldJellyfinToken: secrets.New("tok")}

	server, err := newJellyfinServer(&acct, fields, httpx.NewClient())
	require.NoError(t, err)
	assert.NotNil(t, server.Source())

	_, err = newJellyfinServer(&acct, map[string]secrets.Secret{}, httpx.NewClient())
	require.ErrorIs(t, err, ErrMissingDetails)

	bad := acct
	bad.URL = "jf.example"
	_, err = newJellyfinServer(&bad, fields, httpx.NewClient())
	require.ErrorIs(t, err, jellyfin.ErrBadURL)
}

// TestJellyfinDescribe covers what gofi source test asks of the server: that it runs Jellyfin
// and takes the token, with a refused token failing the check.
func TestJellyfinDescribe(t *testing.T) {
	t.Parallel()

	server, _ := jellyfinBrowser(t, jellyfinCatalog{albums: 2}, jellyfinToken)
	ctx := t.Context()

	software, err := server.Describe(ctx)
	require.NoError(t, err)
	assert.Equal(t, KindJellyfin, software)

	refused, _ := jellyfinBrowser(t, jellyfinCatalog{albums: 2}, "wrong")

	_, err = refused.Describe(ctx)
	require.ErrorIs(t, err, jellyfin.ErrBadCredentials)
}

// TestJellyfinAlbums covers pages of the newest albums with the listing's total, an album
// artist's albums, and the refusals, each costing at most one request.
func TestJellyfinAlbums(t *testing.T) {
	t.Parallel()

	// tests lists each album page asked for and what the server should answer.
	tests := []struct {
		// name names the case.
		name string
		// wantErr is the error the page should fail with, or nil.
		wantErr error
		// want are the Refs of the albums on the page.
		want []string
		// query is the page asked for.
		query sources.AlbumQuery
		// total is how many albums the listing holds.
		total int
		// calls is how many requests the page should cost.
		calls int
	}{
		{
			name: "first page", query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: 2},
			want: []string{"j0", "j1"}, total: 5, calls: 1,
		},
		{
			name: "short last page", query: sources.AlbumQuery{Artist: "", Offset: 4, Limit: 2},
			want: []string{"j4"}, total: 5, calls: 1,
		},
		{
			name: "past the end", query: sources.AlbumQuery{Artist: "", Offset: 9, Limit: 2},
			want: []string{}, total: 5, calls: 1,
		},
		{
			name: "album artist's albums", query: sources.AlbumQuery{Artist: "r1", Offset: 0, Limit: 10},
			want: []string{"j2", "j3"}, total: 2, calls: 1,
		},
		{
			name: "page of an album artist's albums", query: sources.AlbumQuery{Artist: "r1", Offset: 1, Limit: 10},
			want: []string{"j3"}, total: 2, calls: 1,
		},
		{
			name: "negative offset", query: sources.AlbumQuery{Artist: "", Offset: -2, Limit: 2},
			wantErr: ErrBadAlbumQuery,
		},
		{
			name: "empty page", query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: 0},
			wantErr: ErrBadAlbumQuery,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := jellyfinBrowser(t, jellyfinCatalog{albums: 5}, jellyfinToken)

			page, err := server.Albums(t.Context(), tt.query)
			assert.Equal(t, tt.calls, count.total())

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

// TestJellyfinAlbumsCarryKey covers an album item becoming an album that carries the source key,
// its first genre and when the server added it, falling back to the album's artists when it
// names no album artist, and a refused token.
func TestJellyfinAlbumsCarryKey(t *testing.T) {
	t.Parallel()

	server, _ := jellyfinBrowser(t, jellyfinCatalog{albums: 1}, jellyfinToken)

	page, err := server.Albums(t.Context(), sources.AlbumQuery{Artist: "", Offset: 0, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, []sources.Album{{
		Source: jellyfinKey, Ref: "j0", Title: "Album 0", Artist: "Artist 0", Genre: "Trip Hop", Added: jellyfinAdded,
		Year: 2001, Tracks: 0, Duration: 2 * time.Minute,
	}}, page.Items)

	album := server.album(&jellyfin.Item{ID: "j9", Name: "Collab", Artists: []string{"A", "B"}})
	assert.Equal(t, "A, B", album.Artist)

	refused, _ := jellyfinBrowser(t, jellyfinCatalog{albums: 1}, "wrong")

	_, err = refused.Albums(t.Context(), sources.AlbumQuery{Artist: "", Offset: 0, Limit: 1})
	require.ErrorIs(t, err, jellyfin.ErrBadCredentials)
}

// TestJellyfinAlbumsSorted covers every order of the whole listing and of one album artist's
// albums: the SortBy and SortOrder each sends, and the server's order coming back unchanged
// with the listing's total. With 22 albums, names sort Album 10 before Album 2, and Artist 10
// before Artist 2. A random listing holds one sample that counts itself, and a page past it or
// an order that names none costs no request.
func TestJellyfinAlbumsSorted(t *testing.T) {
	t.Parallel()

	// tests lists each page asked for, the order it sends and the albums it returns.
	tests := []struct {
		// name names the case.
		name string
		// sortBy and sortOrder are the parameters the server should see.
		sortBy, sortOrder string
		// want are the Refs of the albums on the page.
		want []string
		// query is the page asked for.
		query sources.AlbumQuery
		// total is the listing's total the page should report.
		total int
	}{
		{
			name: "added", query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: 5, Sort: sources.SortAdded},
			sortBy: "DateCreated,SortName", sortOrder: "Descending,Ascending",
			want: []string{"j0", "j1", "j2", "j3", "j4"}, total: 22,
		},
		{
			name: "name", query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: 5, Sort: sources.SortName},
			sortBy: "SortName", sortOrder: "Ascending", want: []string{"j0", "j1", "j10", "j11", "j12"}, total: 22,
		},
		{
			name: "artist", query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: 5, Sort: sources.SortArtist},
			sortBy: "AlbumArtist,SortName", sortOrder: "Ascending,Ascending",
			want: []string{"j0", "j1", "j2", "j3", "j20"}, total: 22,
		},
		{
			name: "year", query: sources.AlbumQuery{Artist: "", Offset: 2, Limit: 3, Sort: sources.SortYear},
			sortBy: "ProductionYear,SortName", sortOrder: "Ascending,Ascending",
			want: []string{"j10", "j11", "j12"}, total: 22,
		},
		{
			name: "plays", query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: 5, Sort: sources.SortPlays},
			sortBy: "PlayCount,SortName", sortOrder: "Descending,Ascending",
			want: []string{"j11", "j14", "j17", "j2", "j20"}, total: 22,
		},
		{
			name: "artist's albums by name", query: sources.AlbumQuery{Artist: "r5", Offset: 0, Limit: 5, Sort: sources.SortName},
			sortBy: "SortName", sortOrder: "Ascending", want: []string{"j10", "j11"}, total: 2,
		},
		{
			name: "artist's albums by plays", query: sources.AlbumQuery{Artist: "r5", Offset: 0, Limit: 5, Sort: sources.SortPlays},
			sortBy: "PlayCount,SortName", sortOrder: "Descending,Ascending", want: []string{"j11", "j10"}, total: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := jellyfinBrowser(t, jellyfinCatalog{albums: 22}, jellyfinToken)

			page, err := server.Albums(t.Context(), tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.want, refs(page.Items))
			assert.Equal(t, tt.total, page.Total)

			sent := count.sent("/Items")
			require.Len(t, sent, 1)

			query, err := url.ParseQuery(sent[0])
			require.NoError(t, err)
			assert.Equal(t, []string{tt.sortBy, tt.sortOrder, tt.query.Artist}, []string{
				query.Get("SortBy"), query.Get("SortOrder"), query.Get("AlbumArtistIds"),
			})
		})
	}

	t.Run("random", func(t *testing.T) {
		t.Parallel()

		server, count := jellyfinBrowser(t, jellyfinCatalog{albums: 22}, jellyfinToken)

		page, err := server.Albums(t.Context(), sources.AlbumQuery{Artist: "", Offset: 0, Limit: 5, Sort: sources.SortRandom})
		require.NoError(t, err)
		assert.Len(t, uniq(refs(page.Items)), 5)
		assert.Equal(t, 5, page.Total, "the sample counts itself, not the server's 22")

		sent := count.sent("/Items")
		require.Len(t, sent, 1)
		assert.Contains(t, sent[0], "SortBy=Random")
	})

	for _, sort := range []sources.AlbumSort{sources.SortRandom, sources.AlbumSort(99)} {
		t.Run("no request/"+sort.String(), func(t *testing.T) {
			t.Parallel()

			server, count := jellyfinBrowser(t, jellyfinCatalog{albums: 22}, jellyfinToken)

			page, err := server.Albums(t.Context(), sources.AlbumQuery{Artist: "", Offset: 5, Limit: 5, Sort: sort})
			assert.Zero(t, count.total())

			if sort != sources.SortRandom {
				require.ErrorIs(t, err, sources.ErrUnsupportedSort)

				return
			}

			require.NoError(t, err)
			assert.Empty(t, page.Items)
			assert.Equal(t, sources.TotalUnknown, page.Total)
		})
	}
}

// TestJellyfinAlbumTracks covers an album's tracks becoming tracks keyed by item ID and
// carrying the source key, their album's ID, their disc and track numbers, genre, format from their streams and
// normalization gains, an
// album the server does not have, an empty album ID that sends no request, and an item without
// an ID being left out.
func TestJellyfinAlbumTracks(t *testing.T) {
	t.Parallel()

	server, count := jellyfinBrowser(t, jellyfinCatalog{albums: 3}, jellyfinToken)
	ctx := t.Context()

	tracks, err := server.AlbumTracks(ctx, "j1")
	require.NoError(t, err)
	assert.Equal(t, []sources.Track{
		{
			Source: jellyfinKey, Ref: "t1-1", Title: "Song 1-1", Artist: "Artist 0", Album: "Album 1",
			AlbumRef: "j1", Genre: "Trip Hop", Format: jellyfinFormat, Gain: jellyfinGain, Year: 2001, Disc: 1, Number: 1, Duration: time.Minute,
		},
		{
			Source: jellyfinKey, Ref: "t1-2", Title: "Song 1-2", Artist: "Artist 0", Album: "Album 1",
			AlbumRef: "j1", Genre: "Trip Hop", Format: jellyfinFormat, Gain: jellyfinGain, Year: 2001, Disc: 1, Number: 2, Duration: time.Minute,
		},
	}, tracks)

	_, err = server.AlbumTracks(ctx, "j9")
	require.ErrorIs(t, err, jellyfin.ErrNotFound)

	_, err = server.AlbumTracks(ctx, "")
	require.ErrorIs(t, err, jellyfin.ErrNotFound)
	assert.Equal(t, 2, count.total(), "an empty album ID sends no request")

	_, ok := server.track(&jellyfin.Item{ID: "", Name: "Untitled"})
	assert.False(t, ok, "an item without an ID cannot be opened")
}

// TestJellyfinSearch covers the three searches finding album artists, albums and tracks that
// carry the source key, albums with their genres and added dates and tracks with their formats,
// a blank query sending nothing, and a refused token failing the search.
func TestJellyfinSearch(t *testing.T) {
	t.Parallel()

	server, count := jellyfinBrowser(t, jellyfinCatalog{albums: 3}, jellyfinToken)
	ctx := t.Context()

	results, err := server.Search(ctx, "1", 2)
	require.NoError(t, err)
	assert.Equal(t, sources.Results{
		Artists: []sources.Artist{{Source: jellyfinKey, Ref: "r1", Name: "Artist 1", Albums: 0}},
		Albums: []sources.Album{{
			Source: jellyfinKey, Ref: "j1", Title: "Album 1", Artist: "Artist 0", Genre: "Trip Hop",
			Added: jellyfinAdded, Year: 2001, Tracks: 0, Duration: 2 * time.Minute,
		}},
		Tracks: []sources.Track{
			{
				Source: jellyfinKey, Ref: "t0-1", Title: "Song 0-1", Artist: "Artist 0", Album: "Album 0",
				AlbumRef: "j0", Genre: "Trip Hop", Format: jellyfinFormat, Gain: jellyfinGain, Year: 2001, Disc: 1, Number: 1, Duration: time.Minute,
			},
			{
				Source: jellyfinKey, Ref: "t1-1", Title: "Song 1-1", Artist: "Artist 0", Album: "Album 1",
				AlbumRef: "j1", Genre: "Trip Hop", Format: jellyfinFormat, Gain: jellyfinGain, Year: 2001, Disc: 1, Number: 1, Duration: time.Minute,
			},
		},
	}, results)
	assert.Equal(t, 3, count.total(), "one request for each kind")

	results, err = server.Search(ctx, "  ", 2)
	require.NoError(t, err)
	assert.Empty(t, results.Artists)
	assert.Empty(t, results.Albums)
	assert.Empty(t, results.Tracks)
	assert.Equal(t, 3, count.total(), "a blank query sends no request")

	refused, _ := jellyfinBrowser(t, jellyfinCatalog{albums: 3}, "wrong")

	_, err = refused.Search(ctx, "1", 2)
	require.ErrorIs(t, err, jellyfin.ErrBadCredentials)
}

// TestJellyfinArtist covers an artist item becoming a listed artist with the album count the
// server sends, which is 0 when it sends none.
func TestJellyfinArtist(t *testing.T) {
	t.Parallel()

	server := &jellyfinServer{client: nil, userID: jellyfinUser, key: jellyfinKey}

	assert.Equal(t, sources.Artist{Source: jellyfinKey, Ref: "r1", Name: "Portishead", Albums: 3},
		server.artist(&jellyfin.Item{ID: "r1", Name: "Portishead", AlbumCount: 3}))
	assert.Equal(t, sources.Artist{Source: jellyfinKey, Ref: "r1", Name: "Portishead", Albums: 0},
		server.artist(&jellyfin.Item{ID: "r1", Name: "Portishead"}))
}
