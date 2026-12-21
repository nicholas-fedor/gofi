// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
)

// TestAlbumGenres covers the genre names read from a library's genre filter. A choice keyed by a
// path whose query names the genre counts like one keyed by its tag ID. A choice that lacks a
// name or a value is left out.
func TestAlbumGenres(t *testing.T) {
	t.Parallel()

	// tests lists each response and the genres it should give.
	tests := []struct {
		// name names the case.
		name string
		// body is the server's response.
		body string
		// want are the genres.
		want []string
	}{
		{
			name: "tag IDs",
			body: `{"MediaContainer":{"Directory":[{"key":"176","title":"Trip Hop"},{"key":"98","title":"Jazz"}]}}`,
			want: []string{"Trip Hop", "Jazz"},
		},
		{
			name: "path key",
			body: `{"MediaContainer":{"Directory":[{"key":"/library/sections/3/all?type=9&genre=176","title":"Trip Hop"}]}}`,
			want: []string{"Trip Hop"},
		},
		{
			name: "incomplete choices",
			body: `{"MediaContainer":{"Directory":[{"key":"176","title":""},{"key":"/library/sections/3/all","title":"Jazz"}]}}`,
			want: []string{},
		},
		{name: "no choices", body: `{"MediaContainer":{"size":0}}`, want: []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			genres, err := cannedServer(t, http.StatusOK, tt.body).AlbumGenres(t.Context(), "3")
			require.NoError(t, err)
			assert.Equal(t, tt.want, genres)
		})
	}
}

// TestAlbumDecades covers the decades read from a library's decade filter, each as its first year.
//
// A choice keyed by a path counts like one keyed by its year, a year inside a decade counts as the
// decade, and a choice that is no year is left out.
func TestAlbumDecades(t *testing.T) {
	t.Parallel()

	body := `{"MediaContainer":{"Directory":[{"key":"2000","title":"2000s"},` +
		`{"key":"/library/sections/3/all?decade=1980","title":"1980s"},{"key":"1995","title":"1990s"},` +
		`{"key":"abc","title":"Odd"},{"key":"0","title":"Unknown"}]}}`

	decades, err := cannedServer(t, http.StatusOK, body).AlbumDecades(t.Context(), "3")
	require.NoError(t, err)
	assert.Equal(t, []int{2000, 1980, 1990}, decades)
}

// TestFilterRequests covers the one request each filter listing sends.
//
// It is the filter's path with the album type. The album type limits the choices to those of the
// albums. A key that is not all digits is refused before any request, and a failed call fails the
// listing.
func TestFilterRequests(t *testing.T) {
	t.Parallel()

	// calls lists each filter listing by the filter's path.
	calls := map[string]func(server *MediaServer, ctx context.Context, key string) error{
		"genre": func(server *MediaServer, ctx context.Context, key string) error {
			_, err := server.AlbumGenres(ctx, key)

			return err
		},
		"decade": func(server *MediaServer, ctx context.Context, key string) error {
			_, err := server.AlbumDecades(ctx, key)

			return err
		},
	}

	for filter, list := range calls {
		t.Run(filter, func(t *testing.T) {
			t.Parallel()

			server, asked := recordingServer(t)
			require.NoError(t, list(server, t.Context(), "12"))

			target := <-asked
			assert.Equal(t, "/library/sections/12/"+filter, target.Path)
			assert.Equal(t, "9", target.Query().Get("type"))

			require.ErrorIs(t, list(refusingServer(t), t.Context(), "1a"), errBadKey)
			require.Error(t, list(cannedServer(t, http.StatusInternalServerError, ""), t.Context(), "12"))
		})
	}
}

// TestAlbumFiltersFake covers the fake's filters. Its second library keys Trip Hop with a tag ID of
// its own and adds Downtempo, and its albums come from the 2000s.
func TestAlbumFiltersFake(t *testing.T) {
	t.Parallel()

	server := newFakeServer(t, plextest.New(t, 0, [2]int{1, 1}))

	genres, err := server.AlbumGenres(t.Context(), "4")
	require.NoError(t, err)
	assert.Equal(t, []string{"Downtempo", "Trip Hop"}, genres)

	first, err := server.genreValue(t.Context(), "3", "Trip Hop")
	require.NoError(t, err)

	second, err := server.genreValue(t.Context(), "4", "Trip Hop")
	require.NoError(t, err)
	assert.NotEqual(t, first, second, "each library keys a genre with a tag ID of its own")

	decades, err := server.AlbumDecades(t.Context(), "4")
	require.NoError(t, err)
	assert.Equal(t, []int{2000}, decades)
}

// TestFilterChoiceValue covers reading a choice's value from its key. That is the key itself, the
// field's value in the query of a key that is a path, or none.
func TestFilterChoiceValue(t *testing.T) {
	t.Parallel()

	// tests lists each key and the genre value it should give.
	tests := []struct {
		// key is the choice's key.
		key string
		// want is the value.
		want string
	}{
		{key: "176", want: "176"},
		{key: "/library/sections/3/all?type=9&genre=176", want: "176"},
		{key: "https://provider.example/library/all?genre=g-1", want: "g-1"},
		{key: "/library/sections/3/all?decade=1990", want: ""},
		{key: "%zz/?genre=1", want: ""},
		{key: "", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			t.Parallel()

			choice := filterChoice{Key: tt.key, Title: "Trip Hop"}
			assert.Equal(t, tt.want, choice.value("genre"))
		})
	}
}
