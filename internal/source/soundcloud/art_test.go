// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/soundcloudtest"
)

// TestArt covers artwork:
//   - a listed track's own, asked for at 500 pixels.
//   - a track without its own artwork, which shows its uploader's avatar.
//   - a track and a playlist no listing named, which are looked up first.
//   - Likes, which has none.
func TestArt(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	src, _ := connected(t, fake)

	_, err := src.PlaylistTracks(t.Context(), soundcloudtest.PlaylistURN(soundcloudtest.RoadTrip))
	require.NoError(t, err)

	for _, ref := range []string{
		soundcloudtest.TrackURN(soundcloudtest.NightDrive), soundcloudtest.TrackURN(soundcloudtest.OnlyAAC),
		soundcloudtest.TrackURN(soundcloudtest.OlderMix), soundcloudtest.PlaylistURN(soundcloudtest.LateNight),
	} {
		image, kind, artErr := src.Art(t.Context(), ref)
		require.NoError(t, artErr, ref)

		data, readErr := io.ReadAll(image)
		require.NoError(t, readErr)
		assert.Equal(t, "image/jpeg", kind)
		assert.Equal(t, []byte{0xff, 0xd8, 0xff}, data[:3])
	}

	assert.Contains(t, fake.CDNCalls(), "GET /artworks-1-t500x500.jpg")
	assert.Contains(t, fake.CDNCalls(), "GET /avatars-3-t500x500.jpg")
	assert.Contains(t, fake.Calls(), "GET /tracks/soundcloud:tracks:8")

	_, _, err = src.Art(t.Context(), LikesRef)
	require.ErrorIs(t, err, source.ErrNoArt)

	_, _, err = src.Art(t.Context(), "nothing")
	require.ErrorIs(t, err, ErrBadRef)
	assert.Zero(t, fake.Leaks())
}

// TestArtHosts covers the hosts an artwork comes from: SoundCloud's CDN over https. An artwork
// a listing names anywhere else, or over plain http, shows none, and nothing is sent for it.
func TestArtHosts(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	src, _ := connected(t, fake)

	for ref, artwork := range map[string]string{
		"soundcloud:tracks:901": "https://images.example/artworks-1-large.jpg",
		"soundcloud:tracks:902": "https://i1.sndcdn.com.example/artworks-1-large.jpg",
		"soundcloud:tracks:903": "http://i1.sndcdn.com/artworks-1-large.jpg",
	} {
		src.known.keep(ref, note{artwork: artwork, access: media.Available})

		_, _, err := src.Art(t.Context(), ref)
		require.ErrorIs(t, err, source.ErrNoArt, artwork)
	}

	assert.Empty(t, fake.CDNCalls())
}

// TestPinnedMedia covers the client the source fetches its media with: it reaches SoundCloud's
// CDN hosts over https, and refuses any other address before anything is sent, as a playlist's
// segment or a redirect could name.
func TestPinnedMedia(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	src, _ := connected(t, fake)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://segments.example/1.aac", http.NoBody)
	require.NoError(t, err)

	_, err = src.media.Do(req) //nolint:bodyclose // A refused request has no response.
	require.ErrorIs(t, err, httpx.ErrOffHost)
}
