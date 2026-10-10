// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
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
		{boardAlbum{"Mezzanine", "Massive Attack", mmss(63, 23), 1998}, "Trip hop", 150 * time.Minute, 11},
		{boardAlbum{"Dummy", "Portishead", mmss(49, 16), 1994}, "Trip hop", 30 * time.Hour, 11},
		{boardAlbum{"Moon Safari", "Air", mmss(43, 46), 1998}, "Downtempo", 40 * time.Hour, 10},
		{boardAlbum{"Endtroducing.....", "DJ Shadow", mmss(63, 3), 1996}, "Instrumental hip hop", daysAgo(3), 13},
		{boardAlbum{"In Rainbows", "Radiohead", mmss(42, 39), 2007}, "Art rock", daysAgo(8), 10},
		{boardAlbum{"Kid A", "Radiohead", mmss(49, 56), 2000}, "Electronic", daysAgo(10), 10},
		{boardAlbum{"Donuts", "J Dilla", mmss(43, 16), 2006}, "Instrumental hip hop", daysAgo(15), 31},
		{boardAlbum{"Since I Left You", "The Avalanches", mmss(60, 5), 2000}, "Plunderphonics", daysAgo(18), 18},
		{boardAlbum{"Selected Ambient Works 85–92", "Aphex Twin", mmss(74, 26), 1992}, "Ambient techno", daysAgo(22), 13},
		{boardAlbum{"Music Has the Right to Children", "Boards of Canada", mmss(70, 44), 1998}, "IDM", daysAgo(35), 18},
		{boardAlbum{"Blue Lines", "Massive Attack", mmss(45, 1), 1991}, "Trip hop", daysAgo(40), 9},
		{boardAlbum{"Homogenic", "Björk", mmss(43, 35), 1997}, "Art pop", daysAgo(50), 10},
		{boardAlbum{"Ágætis byrjun", "Sigur Rós", mmss(71, 50), 1999}, "Post-rock", daysAgo(65), 10},
		{boardAlbum{"Mm..Food", "MF DOOM", mmss(48, 51), 2004}, "Hip hop", daysAgo(70), 15},
		{boardAlbum{"Vespertine", "Björk", mmss(55, 39), 2001}, "Art pop", daysAgo(80), 12},
		{boardAlbum{"Geogaddi", "Boards of Canada", mmss(66, 7), 2002}, "IDM", daysAgo(95), 23},
		{boardAlbum{"Hounds of Love", "Kate Bush", mmss(47, 36), 1985}, "Art pop", daysAgo(100), 12},
		{boardAlbum{"Loveless", "My Bloody Valentine", mmss(48, 36), 1991}, "Shoegaze", daysAgo(125), 11},
		{boardAlbum{"Ambient 1: Music for Airports", "Brian Eno", mmss(48, 27), 1978}, "Ambient", daysAgo(130), 4},
		{boardAlbum{"The Low End Theory", "A Tribe Called Quest", mmss(48, 3), 1991}, "Hip hop", daysAgo(155), 14},
		{boardAlbum{"Untrue", "Burial", mmss(50, 42), 2007}, "UK garage", daysAgo(185), 13},
		{boardAlbum{"Discovery", "Daft Punk", mmss(60, 50), 2001}, "French house", daysAgo(190), 14},
		{boardAlbum{"Heaven or Las Vegas", "Cocteau Twins", mmss(37, 47), 1990}, "Dream pop", daysAgo(215), 10},
		{boardAlbum{"Pink Moon", "Nick Drake", mmss(28, 22), 1972}, "Folk", daysAgo(245), 11},
		{boardAlbum{"Kind of Blue", "Miles Davis", mmss(45, 44), 1959}, "Jazz", daysAgo(277), 5},
		{boardAlbum{"OK Computer", "Radiohead", mmss(53, 21), 1997}, "Art rock", daysAgo(282), 12},
		{boardAlbum{"Maxinquaye", "Tricky", mmss(57, 50), 1995}, "Trip hop", daysAgo(290), 12},
		{boardAlbum{"Illmatic", "Nas", mmss(39, 51), 1994}, "Hip hop", daysAgo(307), 10},
		{boardAlbum{"Treasure", "Cocteau Twins", mmss(41, 8), 1984}, "Dream pop", daysAgo(310), 10},
		{boardAlbum{"Richard D. James Album", "Aphex Twin", mmss(32, 57), 1996}, "IDM", daysAgo(315), 10},
		{boardAlbum{"Takk...", "Sigur Rós", mmss(65, 41), 2005}, "Post-rock", daysAgo(320), 11},
		{boardAlbum{"Souvlaki", "Slowdive", mmss(40, 22), 1993}, "Shoegaze", daysAgo(325), 10},
		{boardAlbum{"Homework", "Daft Punk", mmss(73, 53), 1997}, "French house", daysAgo(337), 16},
		{boardAlbum{"Madvillainy", "Madvillain", mmss(46, 23), 2004}, "Hip hop", daysAgo(340), 22},
		{boardAlbum{"Bryter Layter", "Nick Drake", mmss(39, 13), 1971}, "Folk", daysAgo(345), 10},
		{boardAlbum{"Another Green World", "Brian Eno", mmss(41, 31), 1975}, "Art rock", daysAgo(350), 14},
		{boardAlbum{"Felt Mountain", "Goldfrapp", mmss(40, 41), 2000}, "Downtempo", daysAgo(355), 9},
		{boardAlbum{"Time Out", "The Dave Brubeck Quartet", mmss(38, 28), 1959}, "Jazz", daysAgo(358), 7},
		{boardAlbum{"Leftism", "Leftfield", mmss(70, 16), 1995}, "Electronic", daysAgo(362), 11},
	}

	rows := make([]boardAlbum, 0, len(named))
	for i := range named {
		rows = append(rows, named[i].boardAlbum)
	}

	albums := boardListing(local.Name, designAlbumCount, 0, rows)
	for i := range named {
		albums[i].Genre, albums[i].Tracks = named[i].genre, named[i].tracks
		albums[i].Added = designNow().Add(-named[i].age)
	}

	return albums
}
