// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TrackKey returns the key of a track.
//
// Parameters:
//   - key: the key of the track's source.
//   - ref: the track's Ref.
//
// Returns:
//   - Key: the key.
func TrackKey(key, ref string) Key {
	return Key{Source: key, Ref: ref, Kind: KindTrack}
}

// AlbumKey returns the key of an album.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - Key: the key.
func AlbumKey(album *catalog.Album) Key {
	return Key{Source: album.Source, Ref: album.Ref, Kind: KindAlbum}
}

// ArtistKey returns the key of an artist.
//
// Parameters:
//   - artist: the artist.
//
// Returns:
//   - Key: the key.
func ArtistKey(artist *catalog.Artist) Key {
	return Key{Source: artist.Source, Ref: artist.Ref, Kind: KindArtist}
}

// StreamKey returns the key a queued radio stream is marked under. The key holds its stream address
// in a station's place. No station's ID takes that place, since an ID is digits alone.
//
// Parameters:
//   - rawURL: the stream address, as the queue item holds it.
//
// Returns:
//   - Key: the key.
func StreamKey(rawURL string) Key {
	return Key{Source: source.RadioKey, Ref: rawURL, Kind: KindStation}
}

// stream reports whether a key is a queued radio stream's, as [StreamKey] returns it: a station's
// key whose ref is no station's ID.
//
// Returns:
//   - bool: whether it is.
func (k Key) stream() bool {
	if k.Kind != KindStation || k.Source != source.RadioKey {
		return false
	}

	_, err := strconv.ParseInt(k.Ref, 10, 64)

	return err != nil
}

// StationKey returns the key of a station the user added.
//
// Parameters:
//   - id: the station's ID.
//
// Returns:
//   - Key: the key.
func StationKey(id int64) Key {
	return Key{Source: source.RadioKey, Ref: strconv.FormatInt(id, 10), Kind: KindStation}
}
