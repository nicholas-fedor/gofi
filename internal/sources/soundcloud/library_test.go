// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/soundcloudtest"
)

// titles returns the titles of tracks.
func titles(tracks []sources.Track) []string {
	names := make([]string, 0, len(tracks))
	for _, track := range tracks {
		names = append(names, track.Title)
	}

	return names
}

// TestPlaylists covers the Playlists view's listing: Likes, Reposts, then the account's
// playlists, read across pages two at a time, with Likes' count and each playlist's, and the
// page after the first taken from the same listing without asking again.
func TestPlaylists(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, &soundcloudtest.Options{PageSize: 2})
	src, _ := connected(t, fake)

	first, err := src.Playlists(t.Context(), sources.ListQuery{Offset: 0, Limit: 3})
	require.NoError(t, err)
	assert.Equal(t, 5, first.Total)
	require.Len(t, first.Items, 3)

	assert.Equal(t, sources.Playlist{
		Source: "soundcloud:7", Ref: LikesRef, Title: "Likes", Owner: "nick", Count: 4, Duration: 0,
	}, first.Items[0])
	assert.Equal(t, RepostsRef, first.Items[1].Ref)
	assert.Equal(t, sources.Playlist{
		Source: "soundcloud:7", Ref: soundcloudtest.PlaylistURN(soundcloudtest.RoadTrip), Title: "Road Trip",
		Owner: "nick", Count: 3, Duration: 12 * time.Second,
	}, first.Items[2])

	asked := len(fake.Calls())

	rest, err := src.Playlists(t.Context(), sources.ListQuery{Offset: 3, Limit: 3})
	require.NoError(t, err)
	assert.Equal(t, []string{"Late Night", "Empty"}, []string{rest.Items[0].Title, rest.Items[1].Title})
	assert.Len(t, fake.Calls(), asked, "the next page comes from the same listing")

	past, err := src.Playlists(t.Context(), sources.ListQuery{Offset: 9, Limit: 3})
	require.NoError(t, err)
	assert.Empty(t, past.Items)

	_, err = src.Playlists(t.Context(), sources.ListQuery{Offset: -1, Limit: 3})
	require.ErrorIs(t, err, remote.ErrBadListQuery)
}

// TestPlaylistTracks covers the tracks of Likes, of Reposts and of a playlist, read across pages
// with every access level, the uploader as each track's artist, each track's availability
// remembered, and a ref that is no playlist.
func TestPlaylistTracks(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, &soundcloudtest.Options{PageSize: 3})
	src, _ := connected(t, fake)

	likes, err := src.PlaylistTracks(t.Context(), LikesRef)
	require.NoError(t, err)
	assert.Equal(t, []string{"Night Drive", "Morning Light", "Teaser", "Locked Away"}, titles(likes))
	assert.Contains(t, fake.Calls(), "GET /me/likes/tracks")

	night := likes[0]
	assert.Equal(t, soundcloudtest.TrackURN(soundcloudtest.NightDrive), night.Ref)
	assert.Equal(t, night.Ref, night.AlbumRef)
	assert.Equal(t, "coastals", night.Artist)
	assert.Equal(t, 4*time.Second, night.Duration)
	assert.Equal(t, 2026, night.Year)

	assert.Equal(t, sources.Available, src.Availability(likes[0].Ref))
	assert.Equal(t, sources.PreviewOnly, src.Availability(likes[2].Ref))
	assert.Equal(t, sources.Unavailable, src.Availability(likes[3].Ref))
	assert.Equal(t, sources.Available, src.Availability("soundcloud:tracks:404"), "an unlisted track")

	reposts, err := src.PlaylistTracks(t.Context(), RepostsRef)
	require.NoError(t, err)
	assert.Equal(t, []string{"Older Mix"}, titles(reposts))

	road, err := src.AlbumTracks(t.Context(), soundcloudtest.PlaylistURN(soundcloudtest.RoadTrip))
	require.NoError(t, err)
	assert.Equal(t, []string{"Night Drive", "Morning Light", "Only AAC"}, titles(road))

	_, err = src.PlaylistTracks(t.Context(), "soundcloud:users:1")
	require.ErrorIs(t, err, ErrBadRef)

	_, err = src.PlaylistTracks(t.Context(), soundcloudtest.PlaylistURN(999))
	require.ErrorIs(t, err, ErrNotFound)
}

// TestAlbums covers the empty album listing of a source organized around playlists.
func TestAlbums(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	src, _ := connected(t, fake)

	page, err := src.Albums(t.Context(), sources.AlbumQuery{Artist: "", Offset: 0, Limit: 10, Sort: sources.SortAdded})
	require.NoError(t, err)
	assert.Empty(t, page.Items)

	_, err = src.Albums(t.Context(), sources.AlbumQuery{Artist: "", Offset: 0, Limit: 10, Sort: sources.SortName})
	require.ErrorIs(t, err, sources.ErrUnsupportedSort)
}
