// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonictest

import (
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// sortFixture returns albums newest first. Their names, artists, years, and play counts each give a
// different order. The albums include two never played, and names and artists differ in case.
//
// Returns:
//   - []fixture.Album: the albums.
func sortFixture() []fixture.Album {
	track := []fixture.Track{{Title: "One", Length: time.Minute}}

	return []fixture.Album{
		{Title: "Mezzanine", Artist: "Massive Attack", Year: 1998, Plays: 9, Tracks: track},
		{Title: "blue Lines", Artist: "Massive Attack", Year: 1991, Plays: 0, Tracks: track},
		{Title: "Geogaddi", Artist: "Boards of Canada", Year: 2002, Plays: 3, Tracks: track},
		{Title: "Homogenic", Artist: "björk", Year: 1997, Plays: 0, Tracks: track},
	}
}

// titles returns the names of albums, in order.
//
// Parameters:
//   - albums: the albums.
//
// Returns:
//   - []string: the names.
func titles(albums []api.Album) []string {
	names := make([]string, 0, len(albums))

	for i := range albums {
		names = append(names, albums[i].Name)
	}

	return names
}

// TestSubsonicAlbumList covers the fake's getAlbumList2 lists through gofi's own Subsonic client,
// for every album order:
//   - the newest, in the fake's own order.
//   - names and artists, ignoring case.
//   - years, the oldest first.
//   - play counts, the most first, without the albums never played.
//
// Each list comes with its total and play counts, and a random list has every album once.
func TestSubsonicAlbumList(t *testing.T) {
	t.Parallel()

	server := New(sortFixture())
	t.Cleanup(server.Close)

	auth, err := api.TokenAuth(server.User, secrets.New(server.Password))
	require.NoError(t, err)

	client, err := api.New(server.URL(), auth, httpx.NewClient())
	require.NoError(t, err)

	// tests lists each order and the list it returns.
	tests := []struct {
		// want are the names on the list, in order.
		want []string
		// sort is the order asked for.
		sort catalog.AlbumSort
	}{
		{sort: catalog.SortAdded, want: []string{"Mezzanine", "blue Lines", "Geogaddi", "Homogenic"}},
		{sort: catalog.SortName, want: []string{"blue Lines", "Geogaddi", "Homogenic", "Mezzanine"}},
		{sort: catalog.SortArtist, want: []string{"Homogenic", "Geogaddi", "blue Lines", "Mezzanine"}},
		{sort: catalog.SortYear, want: []string{"blue Lines", "Homogenic", "Mezzanine", "Geogaddi"}},
		{sort: catalog.SortPlays, want: []string{"Mezzanine", "Geogaddi"}},
	}

	for _, tt := range tests {
		t.Run(tt.sort.String(), func(t *testing.T) {
			t.Parallel()

			albums, total, err := client.AlbumList(t.Context(), &catalog.AlbumQuery{Sort: tt.sort}, 0, 10)
			require.NoError(t, err)
			assert.Equal(t, tt.want, titles(albums))
			assert.Equal(t, len(tt.want), total)
		})
	}

	t.Run("play counts", func(t *testing.T) {
		t.Parallel()

		albums, _, err := client.AlbumList(t.Context(), &catalog.AlbumQuery{Sort: catalog.SortPlays}, 0, 10)
		require.NoError(t, err)
		require.Len(t, albums, 2)
		assert.Equal(t, []int{9, 3}, []int{albums[0].PlayCount, albums[1].PlayCount})
	})

	t.Run("random", func(t *testing.T) {
		t.Parallel()

		albums, total, err := client.AlbumList(t.Context(), &catalog.AlbumQuery{Sort: catalog.SortRandom}, 0, 10)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"Mezzanine", "blue Lines", "Geogaddi", "Homogenic"}, titles(albums))
		assert.Equal(t, 4, total)
	})
}

// TestSubsonicListOrder covers the lists the fake refuses, which are a list type it does not know
// and a byYear list without both years. A byYear list from a later year to an earlier one runs
// newest first, and leaves out the years outside it.
func TestSubsonicListOrder(t *testing.T) {
	t.Parallel()

	server := New(sortFixture())
	t.Cleanup(server.Close)

	for _, query := range []url.Values{
		{"type": {"odd"}},
		{"type": {"byYear"}, "fromYear": {"1990"}},
		{"type": {"byYear"}, "toYear": {"1990"}},
	} {
		order, known := server.listOrder(query)
		assert.False(t, known, query.Encode())
		assert.Nil(t, order, query.Encode())
	}

	order, known := server.listOrder(url.Values{"type": {"byYear"}, "fromYear": {"2000"}, "toYear": {"1995"}})
	require.True(t, known)
	assert.Equal(t, []int{0, 3}, order, "Mezzanine of 1998, then Homogenic of 1997")
}
