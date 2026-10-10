// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestAlbumListSorts covers the getAlbumList2 list each album order asks for: the type, the
// byYear list spanning every year from 0 so that albums without a year are listed too, and no
// years for the other lists. The paging stays the caller's.
func TestAlbumListSorts(t *testing.T) {
	t.Parallel()

	// tests lists each order and the parameters it sends beyond the paging.
	tests := []struct {
		// want are the list parameters the server sees.
		want url.Values
		// sort is the order asked for.
		sort sources.AlbumSort
	}{
		{sort: sources.SortAdded, want: url.Values{"type": {"newest"}}},
		{sort: sources.SortName, want: url.Values{"type": {"alphabeticalByName"}}},
		{sort: sources.SortArtist, want: url.Values{"type": {"alphabeticalByArtist"}}},
		{sort: sources.SortYear, want: url.Values{"type": {"byYear"}, "fromYear": {"0"}, "toYear": {"9999"}}},
		{sort: sources.SortPlays, want: url.Values{"type": {"frequent"}}},
		{sort: sources.SortRandom, want: url.Values{"type": {"random"}}},
	}

	for _, tt := range tests {
		t.Run(tt.sort.String(), func(t *testing.T) {
			t.Parallel()

			server := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
				query := r.URL.Query()
				assert.Equal(t, "/rest/getAlbumList2", r.URL.Path)
				assert.Equal(t, "20", query.Get("offset"))
				assert.Equal(t, "5", query.Get("size"))

				for _, name := range []string{"type", "fromYear", "toYear"} {
					assert.Equal(t, tt.want.Get(name), query.Get(name), name)
				}

				writeJSON(w, pageOfOne)
			})

			albums, _, err := newClient(t, server, testPassword).AlbumList(t.Context(), tt.sort, 20, 5)
			require.NoError(t, err)
			require.Len(t, albums, 1)
			assert.Equal(t, "al1", albums[0].ID)
		})
	}
}

// TestAlbumListUnknownSort covers refusing a value that names no order before any request,
// with an error that matches the contract's refusal and errors.ErrUnsupported.
func TestAlbumListUnknownSort(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	server := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		writeJSON(w, pageOfOne)
	})

	albums, total, err := newClient(t, server, testPassword).AlbumList(t.Context(), sources.AlbumSort(99), 0, 5)
	require.ErrorIs(t, err, sources.ErrUnsupportedSort)
	require.ErrorContains(t, err, "AlbumSort(99)")
	assert.Nil(t, albums)
	assert.Zero(t, total)
	assert.Zero(t, calls.Load())
}

// TestAlbumPlayCount covers reading an album's play count from the list it arrives in, and an
// album the server sends without one.
func TestAlbumPlayCount(t *testing.T) {
	t.Parallel()

	server := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, `{"subsonic-response":{"status":"ok","albumList2":{"album":[
			{"id":"al1","name":"Mezzanine","playCount":42},
			{"id":"al2","name":"Dummy"}
		]}}}`)
	})

	albums, _, err := newClient(t, server, testPassword).AlbumList(t.Context(), sources.SortPlays, 0, 5)
	require.NoError(t, err)
	require.Len(t, albums, 2)
	assert.Equal(t, 42, albums[0].PlayCount)
	assert.Zero(t, albums[1].PlayCount)
}
