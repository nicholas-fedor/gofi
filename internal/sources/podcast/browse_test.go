// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestAlbums covers listing the podcasts as albums: by title, by author, newest added first, one
// page at a time with the full count, no albums for an artist, and orders podcasts have no data
// for refused.
func TestAlbums(t *testing.T) {
	t.Parallel()

	source, _, _ := subscribed(t, newHost(t))

	tests := []struct {
		// name names the case.
		name string
		// query is the page asked for.
		query media.AlbumQuery
		// titles are the titles of the page.
		titles []string
	}{
		{name: "by name", query: media.AlbumQuery{Sort: media.SortName, Limit: 10}, titles: []string{"Song Exploder"}},
		{name: "by artist", query: media.AlbumQuery{Sort: media.SortArtist, Limit: 10}, titles: []string{"Song Exploder"}},
		{name: "added", query: media.AlbumQuery{Sort: media.SortAdded, Limit: 10}, titles: []string{"Song Exploder"}},
		{name: "past the end", query: media.AlbumQuery{Offset: 5, Limit: 10}, titles: []string{}},
		{name: "an artist's", query: media.AlbumQuery{Artist: "x", Limit: 10}, titles: []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			page, err := source.Albums(t.Context(), tt.query)
			require.NoError(t, err)

			titles := []string{}
			for _, album := range page.Items {
				titles = append(titles, album.Title)
			}

			assert.Equal(t, tt.titles, titles)
		})
	}

	page, err := source.Albums(t.Context(), media.AlbumQuery{Limit: 10})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.Equal(t, 1, page.Total)

	album := page.Items[0]
	assert.Equal(t, sources.PodcastKey, album.Source)
	assert.Equal(t, "Hrishikesh Hirway", album.Artist)
	assert.Equal(t, 5, album.Tracks)

	for _, order := range []media.AlbumSort{media.SortYear, media.SortPlays, media.SortRandom, 99} {
		_, err = source.Albums(t.Context(), media.AlbumQuery{Sort: order, Limit: 10})
		require.ErrorIs(t, err, media.ErrUnsupportedSort)
	}
}

// TestAlbumOrders covers how podcasts sort: by title ignoring case, by author then title, and
// the most recently added first.
func TestAlbumOrders(t *testing.T) {
	t.Parallel()

	first := podcasts.Podcast{Title: "alpha", Author: "Zed"}
	second := podcasts.Podcast{Title: "Beta", Author: "Amy"}

	byName, err := albumOrder(media.SortName)
	require.NoError(t, err)
	assert.Negative(t, byName(first, second))

	byArtist, err := albumOrder(media.SortArtist)
	require.NoError(t, err)
	assert.Positive(t, byArtist(first, second))

	second.Added = first.Added.Add(1)

	added, err := albumOrder(media.SortAdded)
	require.NoError(t, err)
	assert.Positive(t, added(first, second), "the newer one first")
}

// TestAlbumTracks covers a podcast's episodes as tracks: newest first, playing from the
// podcast source by the episode's ID, with the podcast as their album.
func TestAlbumTracks(t *testing.T) {
	t.Parallel()

	source, _, episodes := subscribed(t, newHost(t))

	page, err := source.Albums(t.Context(), media.AlbumQuery{Limit: 1})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)

	tracks, err := source.AlbumTracks(t.Context(), page.Items[0].Ref)
	require.NoError(t, err)
	require.Len(t, tracks, 5)

	assert.Equal(t, "Ranged", tracks[0].Title)
	assert.Equal(t, podcasts.Ref(episodes["Ranged"].ID), tracks[0].Ref)
	assert.Equal(t, sources.PodcastKey, tracks[0].Source)
	assert.Equal(t, "Song Exploder", tracks[0].Album)
	assert.Equal(t, page.Items[0].Ref, tracks[0].AlbumRef)
	assert.Equal(t, playback.ItemOf(tracks[0]), podcasts.Item(&podcasts.Podcast{
		ID: episodes["Ranged"].PodcastID, Title: "Song Exploder", Author: "Hrishikesh Hirway",
	}, new(episodes["Ranged"])), "a track plays as the episode's own item")

	_, err = source.AlbumTracks(t.Context(), "nope")
	require.ErrorIs(t, err, podcasts.ErrBadRef)

	_, err = source.AlbumTracks(t.Context(), "999")
	require.ErrorIs(t, err, podcasts.ErrNoPodcast)
}

// TestSearch covers searching the podcasts: a podcast matches as an album and its episodes as
// tracks, from the database.
func TestSearch(t *testing.T) {
	t.Parallel()

	source, _, _ := subscribed(t, newHost(t))

	results, err := source.Search(t.Context(), "exploder", 10)
	require.NoError(t, err)
	require.Len(t, results.Albums, 1)
	assert.Empty(t, results.Tracks)

	results, err = source.Search(t.Context(), "RANGED", 10)
	require.NoError(t, err)
	assert.Empty(t, results.Albums)
	require.Len(t, results.Tracks, 1)
	assert.Equal(t, "Ranged", results.Tracks[0].Title)
	assert.Equal(t, "Song Exploder", results.Tracks[0].Album)
}
