// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// entryFixture reads a listing or a video that yt-dlp printed.
//
// Parameters:
//   - t: the test.
//   - name: the fixture's file.
//
// Returns:
//   - *entry: the listing or the video.
func entryFixture(t *testing.T, name string) *entry {
	t.Helper()

	found := new(entry)
	require.NoError(t, json.Unmarshal(fixture(t, name), found))

	return found
}

// TestSearchTracks covers the videos of a flat search. Each plays by its ID and is by its channel
// without " - Topic". An upcoming premiere, a members-only video, and a channel are left out.
func TestSearchTracks(t *testing.T) {
	t.Parallel()

	listing := entryFixture(t, "search.json")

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

	listing := entryFixture(t, "playlist-search.json")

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

// TestPlaylistListing covers a flat playlist's own details and its playable videos, with a private
// one left out.
func TestPlaylistListing(t *testing.T) {
	t.Parallel()

	listing := entryFixture(t, "playlist.json")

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

// TestVideoTrack covers the track title, the artists, the album, and the release year of a YouTube
// Music song.
func TestVideoTrack(t *testing.T) {
	t.Parallel()

	video := entryFixture(t, "video.json")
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
