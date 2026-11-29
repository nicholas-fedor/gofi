// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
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

	assert.Equal(t, catalog.Available, availabilityOf("playable"))
	assert.Equal(t, catalog.Available, availabilityOf(""))
	assert.Equal(t, catalog.PreviewOnly, availabilityOf("preview"))
	assert.Equal(t, catalog.Unavailable, availabilityOf("blocked"))

	assert.Empty(t, catalog.Available.String())
	assert.Equal(t, "preview only", catalog.PreviewOnly.String())
	assert.Equal(t, "unavailable", catalog.Unavailable.String())
	assert.Empty(t, catalog.Availability(9).String())
}

// TestTracksOf covers a listing with an entry that is no track, which is left out.
func TestTracksOf(t *testing.T) {
	t.Parallel()

	src := &service{api: nil, media: nil, known: newNotes(), lists: newListing(), key: "soundcloud:7"}

	got := src.tracksOf([]track{{URN: "soundcloud:tracks:1", Title: "One"}, {URN: "soundcloud:users:2"}})
	require.Len(t, got, 1)
	assert.Equal(t, "soundcloud:7", got[0].Source)
	require.ErrorIs(t, checkTrack("soundcloud:tracks:x"), errBadRef)
	require.NoError(t, checkTrack("soundcloud:tracks:12"))
}

// TestLengths covers the lengths in milliseconds the API writes for a track and a playlist, and
// the lengths that read as unknown: a negative one, and one too long for a duration, which would
// otherwise wrap.
func TestLengths(t *testing.T) {
	t.Parallel()

	src := &service{api: nil, media: nil, known: newNotes(), lists: newListing(), key: "soundcloud:7"}

	// tests lists each length the API writes and the length it gives.
	tests := []struct {
		// name names the case.
		name string
		// ms is the length the API writes.
		ms int64
		// want is the length.
		want time.Duration
	}{
		{name: "known", ms: 90_000, want: 90 * time.Second},
		{name: "negative", ms: -1, want: 0},
		{name: "too long", ms: math.MaxInt64, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, src.trackOf(&track{URN: "soundcloud:tracks:1", Duration: tt.ms}).Duration)
			assert.Equal(t, tt.want, src.playlistOf(&playlist{URN: "soundcloud:playlists:1", Duration: tt.ms}).Duration)
		})
	}
}

// TestAPIDate covers the dates the API writes: in the format its Playlist examples show, and in
// RFC 3339, the date-time format its User schema names. Any other date reads as no date.
func TestAPIDate(t *testing.T) {
	t.Parallel()

	at := time.Date(2017, time.April, 10, 14, 48, 3, 0, time.UTC)

	// tests lists each date and the time it reads as.
	tests := []struct {
		// want is the time.
		want time.Time
		// date is the date as the API writes it.
		date string
	}{
		{date: "2017/04/10 14:48:03 +0000", want: at},
		{date: "2017-04-10T14:48:03Z", want: at},
		{date: "2017-04-10T16:48:03+02:00", want: at},
		{date: "", want: time.Time{}},
		{date: "10 April 2017", want: time.Time{}},
	}

	for _, tt := range tests {
		t.Run(tt.date, func(t *testing.T) {
			t.Parallel()

			assert.True(t, tt.want.Equal(apiDate(tt.date)), apiDate(tt.date).String())
		})
	}
}
