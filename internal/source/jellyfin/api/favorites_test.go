// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
)

// TestFavoriteMarks covers marking an item as a favorite, with a POST, and unmarking it, with a
// DELETE, both for the user named in the query.
func TestFavoriteMarks(t *testing.T) {
	t.Parallel()

	client, seen := reports(t)

	require.NoError(t, client.MarkFavorite(t.Context(), jellyfintest.CatalogUserID, "item-1"))
	require.NoError(t, client.UnmarkFavorite(t.Context(), jellyfintest.CatalogUserID, "item 2"))

	got := seen()
	require.Len(t, got, 2)
	assert.Equal(t, http.MethodPost, got[0].method)
	assert.Equal(t, "/UserFavoriteItems/item-1", got[0].path)
	assert.Equal(t, "userId="+jellyfintest.CatalogUserID, got[0].query)
	assert.Equal(t, http.MethodDelete, got[1].method)
	assert.Equal(t, "/UserFavoriteItems/item 2", got[1].path, "the ID is escaped in the path")
}

// TestFavorites covers the user's favorites: one listing of tracks, albums and artists that are
// favorites, split by their item type, with an item of another type left out. A failed listing is
// an error.
func TestFavorites(t *testing.T) {
	t.Parallel()

	server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if r.URL.Path != "/Items" || query.Get("IsFavorite") != "true" ||
			query.Get("IncludeItemTypes") != "Audio,MusicAlbum,MusicArtist" || query.Get("Recursive") != "true" {
			http.NotFound(w, r)

			return
		}

		if query.Get("userId") == "nobody" {
			http.Error(w, "down", http.StatusInternalServerError)

			return
		}

		writeJSON(w, `{"TotalRecordCount":4,"Items":[
			{"Id":"a1","Name":"Angel","Type":"Audio"},
			{"Id":"al1","Name":"Mezzanine","Type":"MusicAlbum"},
			{"Id":"ar1","Name":"Massive Attack","Type":"MusicArtist"},
			{"Id":"v1","Name":"A video","Type":"MusicVideo"}]}`)
	})
	client := newClient(t, server, jellyfintest.ServerToken)

	favs, err := client.Favorites(t.Context(), jellyfintest.CatalogUserID)
	require.NoError(t, err)
	assert.Equal(t, []string{"a1"}, ids(favs.Tracks))
	assert.Equal(t, []string{"al1"}, ids(favs.Albums))
	assert.Equal(t, []string{"ar1"}, ids(favs.Artists))

	_, err = client.Favorites(t.Context(), "nobody")
	require.Error(t, err)
}
