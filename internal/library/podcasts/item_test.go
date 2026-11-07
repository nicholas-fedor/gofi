// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestItem covers the queue item of an episode:
//   - the podcast source, with the episode's ID as its ref, never an address.
//   - the podcast as its album and the author as its artist.
//   - its year and length.
//   - its codec, from the enclosure's media type.
func TestItem(t *testing.T) {
	t.Parallel()

	podcast := Podcast{ID: 4, Title: "Song Exploder", Author: "Hrishikesh Hirway"}
	episode := Episode{
		ID: 17, Title: "Bonobo - Kerala", EnclosureURL: "https://cdn.example/a.mp3?token=x", EnclosureType: "audio/mpeg",
		Published: time.Date(2026, time.October, 9, 0, 0, 0, 0, time.UTC), Duration: 18 * time.Minute,
	}

	item := Item(&podcast, &episode)

	assert.Equal(t, queue.Item{
		Source: source.PodcastKey, Ref: "17", Title: "Bonobo - Kerala", Artist: "Hrishikesh Hirway", Album: "Song Exploder",
		AlbumRef: "4", Format: audio.Format{Codec: "MP3"}, Year: 2026, Duration: 18 * time.Minute,
	}, item)

	unknown := Item(&podcast, &Episode{ID: 18, Title: "Untyped"})
	assert.Empty(t, unknown.Format.Codec)
	assert.Zero(t, unknown.Year)
}

// TestParseRef covers reading the ID in a ref, and refusing a ref that holds none.
func TestParseRef(t *testing.T) {
	t.Parallel()

	id, err := ParseRef(Ref(42))
	require.NoError(t, err)
	assert.Equal(t, int64(42), id)

	for _, bad := range []string{"", "0", "-3", "https://cdn.example/a.mp3", "4x"} {
		_, err = ParseRef(bad)
		require.ErrorIs(t, err, ErrBadRef, bad)
	}
}
