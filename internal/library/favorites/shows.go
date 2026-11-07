// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// AsAlbum returns the album a favorite album shows as.
//
// Returns:
//   - catalog.Album: the album, under the favorite's source and ref.
func (f *Favorite) AsAlbum() catalog.Album {
	return catalog.Album{
		Added: f.Added, Source: f.Source, Ref: f.Ref, Title: f.Title, Artist: f.Artist, Genre: "", Year: f.Year,
		Tracks: 0, Duration: f.Duration,
	}
}

// AsTrack returns the track a favorite of any kind shows as. The track has its title, its artist,
// its album and its length, under its own source and ref.
//
// Returns:
//   - catalog.Track: the track.
func (f *Favorite) AsTrack() catalog.Track {
	return catalog.Track{
		Source: f.Source, Ref: f.Ref, Title: f.Title, Artist: f.Artist, Album: f.Album, AlbumRef: f.AlbumRef,
		Genre: "", Format: audio.Format{}, Gain: audio.Gain{}, Year: f.Year, Disc: 0, Number: 0,
		Duration: f.Duration,
	}
}
