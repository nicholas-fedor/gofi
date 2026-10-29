// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
