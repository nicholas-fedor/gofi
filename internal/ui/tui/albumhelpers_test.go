// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// designAlbum is an album the Albums boards name, with the columns the 120x36 and 200x50 boards
// add.
type designAlbum struct {
	boardAlbum

	// genre is the album's genre.
	genre string
	// age is how long before designNow the album was added, which the added time counts.
	age time.Duration
	// tracks is the album's track count.
	tracks int
}

// day is a day, for the ages of the design albums.
const day = 24 * time.Hour

// designNow returns the time the design boards' added times count from.
func designNow() time.Time {
	return time.Date(2026, time.October, 9, 12, 0, 0, 0, time.UTC)
}

// daysAgo returns an age of n days and five hours, so the board's added times stay clear of the
// boundaries between their units.
func daysAgo(n int) time.Duration {
	return time.Duration(n)*day + 5*time.Hour
}

// designAlbums returns the local albums the design boards list, with the track counts, genres
// and added times the 120x36 and 200x50 boards show, padded with untitled albums up to the total
// the boards report.
func designAlbums() []sources.Album {
	named := []designAlbum{
		{boardAlbum{"Mezzanine", "Massive Attack", designtest.MinSec(63, 23), 1998}, "Trip hop", 150 * time.Minute, 11},
		{boardAlbum{"Dummy", "Portishead", designtest.MinSec(49, 16), 1994}, "Trip hop", 30 * time.Hour, 11},
		{boardAlbum{"Moon Safari", "Air", designtest.MinSec(43, 46), 1998}, "Downtempo", 40 * time.Hour, 10},
		{boardAlbum{"Endtroducing.....", "DJ Shadow", designtest.MinSec(63, 3), 1996}, "Instrumental hip hop", daysAgo(3), 13},
		{boardAlbum{"In Rainbows", "Radiohead", designtest.MinSec(42, 39), 2007}, "Art rock", daysAgo(8), 10},
		{boardAlbum{"Kid A", "Radiohead", designtest.MinSec(49, 56), 2000}, "Electronic", daysAgo(10), 10},
		{boardAlbum{"Donuts", "J Dilla", designtest.MinSec(43, 16), 2006}, "Instrumental hip hop", daysAgo(15), 31},
		{boardAlbum{"Since I Left You", "The Avalanches", designtest.MinSec(60, 5), 2000}, "Plunderphonics", daysAgo(18), 18},
		{boardAlbum{"Selected Ambient Works 85–92", "Aphex Twin", designtest.MinSec(74, 26), 1992}, "Ambient techno", daysAgo(22), 13},
		{boardAlbum{"Music Has the Right to Children", "Boards of Canada", designtest.MinSec(70, 44), 1998}, "IDM", daysAgo(35), 18},
		{boardAlbum{"Blue Lines", "Massive Attack", designtest.MinSec(45, 1), 1991}, "Trip hop", daysAgo(40), 9},
		{boardAlbum{"Homogenic", "Björk", designtest.MinSec(43, 35), 1997}, "Art pop", daysAgo(50), 10},
		{boardAlbum{"Ágætis byrjun", "Sigur Rós", designtest.MinSec(71, 50), 1999}, "Post-rock", daysAgo(65), 10},
		{boardAlbum{"Mm..Food", "MF DOOM", designtest.MinSec(48, 51), 2004}, "Hip hop", daysAgo(70), 15},
		{boardAlbum{"Vespertine", "Björk", designtest.MinSec(55, 39), 2001}, "Art pop", daysAgo(80), 12},
		{boardAlbum{"Geogaddi", "Boards of Canada", designtest.MinSec(66, 7), 2002}, "IDM", daysAgo(95), 23},
		{boardAlbum{"Hounds of Love", "Kate Bush", designtest.MinSec(47, 36), 1985}, "Art pop", daysAgo(100), 12},
		{boardAlbum{"Loveless", "My Bloody Valentine", designtest.MinSec(48, 36), 1991}, "Shoegaze", daysAgo(125), 11},
		{boardAlbum{"Ambient 1: Music for Airports", "Brian Eno", designtest.MinSec(48, 27), 1978}, "Ambient", daysAgo(130), 4},
		{boardAlbum{"The Low End Theory", "A Tribe Called Quest", designtest.MinSec(48, 3), 1991}, "Hip hop", daysAgo(155), 14},
		{boardAlbum{"Untrue", "Burial", designtest.MinSec(50, 42), 2007}, "UK garage", daysAgo(185), 13},
		{boardAlbum{"Discovery", "Daft Punk", designtest.MinSec(60, 50), 2001}, "French house", daysAgo(190), 14},
		{boardAlbum{"Heaven or Las Vegas", "Cocteau Twins", designtest.MinSec(37, 47), 1990}, "Dream pop", daysAgo(215), 10},
		{boardAlbum{"Pink Moon", "Nick Drake", designtest.MinSec(28, 22), 1972}, "Folk", daysAgo(245), 11},
		{boardAlbum{"Kind of Blue", "Miles Davis", designtest.MinSec(45, 44), 1959}, "Jazz", daysAgo(277), 5},
		{boardAlbum{"OK Computer", "Radiohead", designtest.MinSec(53, 21), 1997}, "Art rock", daysAgo(282), 12},
		{boardAlbum{"Maxinquaye", "Tricky", designtest.MinSec(57, 50), 1995}, "Trip hop", daysAgo(290), 12},
		{boardAlbum{"Illmatic", "Nas", designtest.MinSec(39, 51), 1994}, "Hip hop", daysAgo(307), 10},
		{boardAlbum{"Treasure", "Cocteau Twins", designtest.MinSec(41, 8), 1984}, "Dream pop", daysAgo(310), 10},
		{boardAlbum{"Richard D. James Album", "Aphex Twin", designtest.MinSec(32, 57), 1996}, "IDM", daysAgo(315), 10},
		{boardAlbum{"Takk...", "Sigur Rós", designtest.MinSec(65, 41), 2005}, "Post-rock", daysAgo(320), 11},
		{boardAlbum{"Souvlaki", "Slowdive", designtest.MinSec(40, 22), 1993}, "Shoegaze", daysAgo(325), 10},
		{boardAlbum{"Homework", "Daft Punk", designtest.MinSec(73, 53), 1997}, "French house", daysAgo(337), 16},
		{boardAlbum{"Madvillainy", "Madvillain", designtest.MinSec(46, 23), 2004}, "Hip hop", daysAgo(340), 22},
		{boardAlbum{"Bryter Layter", "Nick Drake", designtest.MinSec(39, 13), 1971}, "Folk", daysAgo(345), 10},
		{boardAlbum{"Another Green World", "Brian Eno", designtest.MinSec(41, 31), 1975}, "Art rock", daysAgo(350), 14},
		{boardAlbum{"Felt Mountain", "Goldfrapp", designtest.MinSec(40, 41), 2000}, "Downtempo", daysAgo(355), 9},
		{boardAlbum{"Time Out", "The Dave Brubeck Quartet", designtest.MinSec(38, 28), 1959}, "Jazz", daysAgo(358), 7},
		{boardAlbum{"Leftism", "Leftfield", designtest.MinSec(70, 16), 1995}, "Electronic", daysAgo(362), 11},
	}

	rows := make([]boardAlbum, 0, len(named))
	for i := range named {
		rows = append(rows, named[i].boardAlbum)
	}

	albums := boardListing(sources.LocalKey, designAlbumCount, 0, rows)
	for i := range named {
		albums[i].Genre, albums[i].Tracks = named[i].genre, named[i].tracks
		albums[i].Added = designNow().Add(-named[i].age)
	}

	return albums
}
