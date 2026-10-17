// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package table

// Columns more than one table lays out, from the 80x24, 120x36 and 200x50 design boards.
const (
	// AlbumMaxWidth caps the album column of an album table without the genre column, as the
	// 120x36 board does, so the artist stays next to the album. A table of playlists caps its
	// playlist column the same.
	AlbumMaxWidth = 38
	// ArtistMaxWidth caps the artist column of an album table without the genre column, and the
	// owner column of a table of playlists.
	ArtistMaxWidth = 30
	// YearWidth is the width of the year column.
	YearWidth = 4
	// LengthWidth is the width of the length column.
	LengthWidth = 6
	// LengthTitle heads the length column of every table.
	LengthTitle = "Length"
	// LengthGap is the space between the length and the column before it, such as the year.
	LengthGap = 2
)
