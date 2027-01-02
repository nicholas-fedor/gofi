// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestRekey covers keying the copies again under other articles. With none, The Beatles sort under
// T, while a sort title the server sent still counts. A second pass changes nothing, and a copy
// made under articles set with UseArticles keys its names by them. The listings kept from before are read again.
func TestRekey(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	albums := []catalog.Album{
		{Source: server, Ref: "al-1", Title: "The Wall", SortTitle: "Wall", Artist: "Pink Floyd", Tracks: 1},
		{Source: server, Ref: "al-2", Title: "Abbey Road", Artist: "The Beatles", Tracks: 1},
		{Source: server, Ref: "al-3", Title: "Blue", Artist: "Joni Mitchell", Tracks: 1},
	}

	fill, err := s.Fill(t.Context(), source.Origin{Key: server}, Albums)
	require.NoError(t, err)
	require.NoError(t, fill.Albums(t.Context(), albums))
	require.NoError(t, fill.Done(t.Context(), "scan 1", "digest 1"))

	fill, err = s.Fill(t.Context(), source.Origin{Key: server}, Tracks)
	require.NoError(t, err)
	require.NoError(t, fill.Tracks(t.Context(), []catalog.DatedTrack{
		{Track: catalog.Track{Source: server, Ref: "t-1", Title: "The Come Together", Artist: "The Beatles"}},
		{Track: catalog.Track{Source: server, Ref: "t-2", Title: "Help!", Artist: "The Beatles"}},
	}))
	require.NoError(t, fill.Done(t.Context(), "scan 1", "digest 1"))

	copies := s.Catalog(source.Origin{Key: server})
	albumsByArtist := catalog.AlbumQuery{Offset: 0, Limit: 10, Sort: catalog.SortArtist}
	tracksByTitle := catalog.TrackQuery{Offset: 0, Limit: 10, Sort: catalog.TrackTitle}

	before, err := copies.Albums(t.Context(), albumsByArtist)
	require.NoError(t, err)
	assert.Equal(t, "Abbey Road", before.Items[0].Title, "The Beatles sort under B")

	tracksBefore, err := copies.Tracks(t.Context(), tracksByTitle)
	require.NoError(t, err)
	assert.Equal(t, "The Come Together", tracksBefore.Items[0].Title)

	changed, err := s.Rekey(t.Context(), nil)
	require.NoError(t, err)
	assert.Equal(t, 3, changed, "the album and the two tracks filed under The Beatles")

	byArtist, err := copies.Albums(t.Context(), albumsByArtist)
	require.NoError(t, err)
	assert.Equal(t, "Abbey Road", byArtist.Items[2].Title, "The Beatles sort under T")

	byTitle, err := copies.Tracks(t.Context(), tracksByTitle)
	require.NoError(t, err)
	assert.Equal(t, "The Come Together", byTitle.Items[1].Title, "the title sorts under T")

	byName, err := s.Catalog(source.Origin{Key: server}).Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 10, Sort: catalog.SortName})
	require.NoError(t, err)
	assert.Equal(t, "The Wall", byName.Items[2].Title, "the server's sort title Wall still counts")

	again, err := s.Rekey(t.Context(), nil)
	require.NoError(t, err)
	assert.Zero(t, again)

	other, _ := newStore(t)
	other.UseArticles(func() catalog.Articles { return nil })

	fill, err = other.Fill(t.Context(), source.Origin{Key: server}, Albums)
	require.NoError(t, err)
	require.NoError(t, fill.Albums(t.Context(), albums))
	require.NoError(t, fill.Done(t.Context(), "scan 1", "digest 1"))

	unchanged, err := other.Rekey(t.Context(), nil)
	require.NoError(t, err)
	assert.Zero(t, unchanged, "the copy was keyed under no articles")
}
