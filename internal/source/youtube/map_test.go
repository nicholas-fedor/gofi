// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// TestSearchTracks covers the videos of a flat search. Each plays by its ID and is by its
// channel without " - Topic". An upcoming premiere, a members-only video and a channel are left
// out.
func TestSearchTracks(t *testing.T) {
	t.Parallel()

	listing, err := decodeEntry(fixture(t, "search.json"))
	require.NoError(t, err)

	tracks := listing.tracks(testKey, lockedAvailability)
	require.Len(t, tracks, 3)

	assert.Equal(t, catalog.Track{
		Source: testKey, Ref: "nTR4o5Qy9dk", Title: "Night Drive (Official Video)", Artist: "The Coastals", Album: "",
		AlbumRef: "nTR4o5Qy9dk", Genre: "", Format: audio.Format{}, Gain: audio.Gain{}, Year: 0, Disc: 0,
		Number: 0, Duration: 213 * time.Second,
	}, tracks[0])
	assert.Equal(t, "The Coastals", tracks[1].Artist, "the Topic channel names its artist")
	assert.Equal(t, "sh0rtVid-01", tracks[2].Ref)
}

// TestSearchPlaylists covers the playlists of a flat search. Playlists and albums are kept with
// their owners, while videos and channels are left out.
func TestSearchPlaylists(t *testing.T) {
	t.Parallel()

	listing, err := decodeEntry(fixture(t, "playlist-search.json"))
	require.NoError(t, err)

	assert.Equal(t, []catalog.Playlist{
		{
			Source: testKey, Ref: "PLfakeNightDriveMix0000000000000001", Title: "Night Drive Essentials",
			Owner: "Night Curator", Count: 0, Duration: 0,
			Smart: false, ReadOnly: false,
		},
		{
			Source: testKey, Ref: "OLAK5uy_fakeCoastlineAlbum000000000000001", Title: "Coastline",
			Owner: "The Coastals", Count: 0, Duration: 0,
		},
	}, listing.playlists(testKey))
}

// TestPlaylistListing covers a flat playlist: its own details, and its playable videos, with a
// private one left out.
func TestPlaylistListing(t *testing.T) {
	t.Parallel()

	listing, err := decodeEntry(fixture(t, "playlist.json"))
	require.NoError(t, err)

	assert.Equal(t, catalog.Playlist{
		Source: testKey, Ref: "PLfakeNightDriveMix0000000000000001", Title: "Night Drive Essentials",
		Owner: "Night Curator", Count: 3, Duration: 0,
		Smart: false, ReadOnly: false,
	}, listing.playlist(testKey))

	refs := make([]string, 0, len(listing.Entries))
	for _, track := range listing.tracks(testKey, lockedAvailability) {
		refs = append(refs, track.Ref)
	}

	assert.Equal(t, []string{"nTR4o5Qy9dk", "Hw7-lights0"}, refs)
}

// TestVideoTrack covers a YouTube Music song's own fields: its track title, every artist, its
// album and its release year.
func TestVideoTrack(t *testing.T) {
	t.Parallel()

	video, err := decodeEntry(fixture(t, "video.json"))
	require.NoError(t, err)
	require.True(t, video.isVideo(lockedAvailability))

	track := video.track(testKey)
	assert.Equal(t, "Night Drive", track.Title)
	assert.Equal(t, "The Coastals, Ada Lune", track.Artist)
	assert.Equal(t, "Coastline", track.Album)
	assert.Equal(t, 2019, track.Year)
	assert.Equal(t, 209*time.Second, track.Duration)

	video.Artist = ""
	assert.Equal(t, "The Coastals, Ada Lune", video.track(testKey).Artist, "the artists list stands in")
}

// TestDecodeEntryFails covers output that is not JSON.
func TestDecodeEntryFails(t *testing.T) {
	t.Parallel()

	_, err := decodeEntry([]byte("WARNING: not json"))
	require.ErrorIs(t, err, ytdlp.ErrBadOutput)
}
