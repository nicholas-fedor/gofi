// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestShows covers the album and the track a favorite shows as, under its own source and ref.
func TestShows(t *testing.T) {
	t.Parallel()

	fav := Favorite{
		Added: time.Unix(10, 0), Source: "navidrome:3", Ref: "tr-1", Title: "Angel", Artist: "Massive Attack",
		Album: "Mezzanine", AlbumRef: "al-1", Year: 1998, Duration: 6 * time.Minute, Kind: KindTrack,
	}

	track := fav.AsTrack()
	assert.Equal(t, []string{"navidrome:3", "tr-1", "Angel", "Massive Attack", "Mezzanine", "al-1"},
		[]string{track.Source, track.Ref, track.Title, track.Artist, track.Album, track.AlbumRef})
	assert.Equal(t, 1998, track.Year)
	assert.Equal(t, 6*time.Minute, track.Duration)

	album := fav.AsAlbum()
	assert.Equal(t, []string{"navidrome:3", "tr-1", "Angel", "Massive Attack"},
		[]string{album.Source, album.Ref, album.Title, album.Artist})
	assert.Equal(t, time.Unix(10, 0), album.Added)
	assert.Zero(t, album.Tracks)
}
