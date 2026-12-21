// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorite

import (
	"github.com/spf13/pflag"
)

// TargetFlags contains the flags of favorite add and favorite remove, which name the current item,
// its album, or its artist, or a station.
type TargetFlags struct {
	// Station names a station the user added.
	Station string
	// Current takes the item being heard.
	Current bool
	// Album takes the current item's album.
	Album bool
	// Artist takes the current item's artist.
	Artist bool
}

// ListFlags contains the flags of favorite list.
type ListFlags struct {
	// Kind lists only the favorites of a kind, or every kind when "".
	Kind string
}

// The flags of favorite add and favorite remove.
const (
	// CurrentFlag names the flag that takes the item being heard.
	CurrentFlag = "current"
	// AlbumFlag names the flag that takes the current item's album.
	AlbumFlag = "album"
	// ArtistFlag names the flag that takes the current item's artist.
	ArtistFlag = "artist"
	// StationFlag names the flag that takes a station.
	StationFlag = "station"
)

// Bind attaches the favorite add or remove flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set of favorite add or favorite remove.
func (tf *TargetFlags) Bind(flags *pflag.FlagSet) {
	// --current (-c) takes the item being heard.
	flags.BoolVarP(&tf.Current, CurrentFlag, "c", false, "Use the current track or station")
	// --album takes the current item's album.
	flags.BoolVar(&tf.Album, AlbumFlag, false, "Use the album of the current track")
	// --artist takes the current item's artist.
	flags.BoolVar(&tf.Artist, ArtistFlag, false, "Use the artist of the current track")
	// --station (-s) takes a station.
	flags.StringVarP(&tf.Station, StationFlag, "s", "", "Name of one of your radio stations")
}

// Bind attaches the favorite list flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set of favorite list.
func (lf *ListFlags) Bind(flags *pflag.FlagSet) {
	// --kind (-k) lists only one kind.
	flags.StringVarP(&lf.Kind, "kind", "k", "", "List only one kind: track, album, artist, or station")
}
