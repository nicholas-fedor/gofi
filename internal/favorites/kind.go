// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"fmt"
)

// Kind is what a favorite is.
type Kind int

// The kinds of favorite.
const (
	// AnyKind stands for every kind, in [Library.List].
	AnyKind Kind = iota
	// KindTrack is a track or a podcast episode.
	KindTrack
	// KindAlbum is an album.
	KindAlbum
	// KindArtist is an artist.
	KindArtist
	// KindStation is a radio station the user added.
	KindStation
)

// Kinds lists the kinds of favorite, in the order a listing of every kind groups them.
//
// Returns:
//   - []Kind: track, album, artist and station.
func Kinds() []Kind {
	return []Kind{KindTrack, KindAlbum, KindArtist, KindStation}
}

// ParseKind returns the kind a name names.
//
// Parameters:
//   - name: track, album, artist or station.
//
// Returns:
//   - Kind: the kind.
//   - error: [ErrBadKind] for any other name.
func ParseKind(name string) (Kind, error) {
	for _, kind := range Kinds() {
		if kind.String() == name {
			return kind, nil
		}
	}

	return AnyKind, fmt.Errorf("%w: %q", ErrBadKind, name)
}

// String names a kind as the database, the IPC protocol and the CLI name it.
//
// Returns:
//   - string: track, album, artist, station, or any for [AnyKind].
func (k Kind) String() string {
	switch k {
	case AnyKind:
		return "any"
	case KindTrack:
		return "track"
	case KindAlbum:
		return "album"
	case KindArtist:
		return "artist"
	case KindStation:
		return "station"
	default:
		return "unknown"
	}
}
