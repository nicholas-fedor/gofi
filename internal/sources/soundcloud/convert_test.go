// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// TestArtURL covers asking for the artwork at 500 pixels whatever size the API's address names,
// and leaving an address that names no size as it is.
func TestArtURL(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"https://i1.sndcdn.com/artworks-abc-large.jpg":    "https://i1.sndcdn.com/artworks-abc-t500x500.jpg",
		"https://i1.sndcdn.com/artworks-abc-t300x300.png": "https://i1.sndcdn.com/artworks-abc-t500x500.png",
		"https://i1.sndcdn.com/avatars-abc-crop.jpg":      "https://i1.sndcdn.com/avatars-abc-t500x500.jpg",
		"https://i1.sndcdn.com/artworks-abc.jpg":          "https://i1.sndcdn.com/artworks-abc.jpg",
	}

	for raw, want := range tests {
		assert.Equal(t, want, artURL(raw), raw)
	}
}

// TestAvailabilityOf covers reading a track's access level, and the text the TUI shows beside
// each availability.
func TestAvailabilityOf(t *testing.T) {
	t.Parallel()

	assert.Equal(t, media.Available, availabilityOf("playable"))
	assert.Equal(t, media.Available, availabilityOf(""))
	assert.Equal(t, media.PreviewOnly, availabilityOf("preview"))
	assert.Equal(t, media.Unavailable, availabilityOf("blocked"))

	assert.Empty(t, media.Available.String())
	assert.Equal(t, "preview only", media.PreviewOnly.String())
	assert.Equal(t, "unavailable", media.Unavailable.String())
	assert.Empty(t, media.Availability(9).String())
}

// TestTracksOf covers a listing with an entry that is no track, which is left out.
func TestTracksOf(t *testing.T) {
	t.Parallel()

	src := &Source{api: nil, media: nil, known: newNotes(), lists: newListing(), key: "soundcloud:7"}

	got := src.tracksOf([]track{{URN: "soundcloud:tracks:1", Title: "One"}, {URN: "soundcloud:users:2"}})
	require.Len(t, got, 1)
	assert.Equal(t, "soundcloud:7", got[0].Source)
	require.ErrorIs(t, checkTrack("soundcloud:tracks:x"), ErrBadRef)
	require.NoError(t, checkTrack("soundcloud:tracks:12"))
}
