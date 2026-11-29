// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resume

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// TestSaveLoadRoundTrip covers that Load returns exactly what a save wrote, including:
//   - non-UTF-8 refs.
//   - a track's format.
//   - the refs of the albums local and server tracks belong to.
//   - the playlist a server track was queued from.
//   - where a track sits on its album.
//   - gain data with every value given and with some missing.
//   - every player setting.
//
// It also covers that a second save replaces the first queue.
func TestSaveLoadRoundTrip(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	saved := queue.Saved{
		Items: []queue.Item{
			{
				Source:   "local",
				Ref:      "/music/a.flac",
				Title:    "a",
				Artist:   "Air",
				Album:    "Moon Safari",
				AlbumRef: "Air\x1fMoon Safari",
				Format:   audio.Format{Codec: "FLAC", BitDepth: 24, SampleRate: 96000, Bitrate: 4608},
				Gain: audio.Gain{
					TrackGain: -7.1, TrackPeak: 0.98, AlbumGain: -6.5, AlbumPeak: 1,
					TrackGainKnown: true, TrackPeakKnown: true, AlbumGainKnown: true, AlbumPeakKnown: true,
				},
				Year:     1998,
				Number:   4,
				Duration: 5*time.Minute + 7*time.Second,
			},
			{Source: "local", Ref: "/music/\xff\xfe-not-utf8.flac", Title: "b"},
			{
				Source: "subsonic:3", Ref: "song-9", Title: "d", AlbumRef: "al-42", Disc: 2, Number: 3,
				From: catalog.Origin{Source: "subsonic:3", Ref: "pl-7"}, TrackCount: 9, Gain: audio.Gain{AlbumGain: 0, AlbumGainKnown: true},
			},
			{Source: "radio", Ref: "station-7", Title: "c", Format: audio.Format{Codec: "MP3", Bitrate: 128}},
		},
		Order:    []int{2, 0, 3, 1},
		Current:  1,
		Position: 83 * time.Second,
		Volume:   0.4,
		Repeat:   queue.RepeatAll,
		Shuffle:  true,
	}

	require.NoError(t, saveQueue(t.Context(), db, &saved))

	loaded, err := load(t.Context(), db)
	require.NoError(t, err)
	assert.Equal(t, saved, loaded)

	saved.Items, saved.Order, saved.Current = saved.Items[:1], []int{0}, 0
	require.NoError(t, saveQueue(t.Context(), db, &saved), "saving again replaces the queue")

	loaded, err = load(t.Context(), db)
	require.NoError(t, err)
	assert.Equal(t, saved, loaded)
}

// TestLoadEmpty covers that Load on an empty store returns an empty queue with no current entry
// and full volume.
func TestLoadEmpty(t *testing.T) {
	t.Parallel()

	loaded, err := load(t.Context(), openStore(t))
	require.NoError(t, err)
	assert.Equal(t, queue.Saved{Current: -1, Volume: 1, Order: []int{}}, loaded)
}

// TestLoadFrom covers the reader LoadFrom returns, which reads the saved state as Load does.
func TestLoadFrom(t *testing.T) {
	t.Parallel()

	db := openStore(t)

	want, err := load(t.Context(), db)
	require.NoError(t, err)

	got, err := LoadFrom(db)(t.Context())
	require.NoError(t, err)
	assert.Equal(t, want, got)
}
