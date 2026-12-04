// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// designAlbum is an album the Albums boards name, with the columns the 120x36 and 200x50 boards
// add.
type designAlbum struct {
	// title is the album name.
	title string
	// artist is the album artist.
	artist string
	// genre is the album's genre.
	genre string
	// length is the album length.
	length time.Duration
	// age is how long before BoardNow the album was added, which the added time counts.
	age time.Duration
	// year is the release year.
	year int
	// tracks is the album's track count.
	tracks int
}

// day is a day, for the ages of the design albums.
const day = 24 * time.Hour

// BoardAlbums returns the local albums the design boards list, with the track counts, genres and
// added times the 120x36 and 200x50 boards show. Untitled albums pad the list up to the total the
// boards report.
//
// Returns:
//   - []catalog.Album: the albums.
//
//nolint:funlen,mnd // The function is the boards' data, and its rows are too wide for one line each.
func BoardAlbums() []catalog.Album {
	named := []designAlbum{
		{
			designtest.BoardAlbum, designtest.BoardArtist, detailGenre, designtest.MinSec(63, 23), 150 * time.Minute,
			1998, 11,
		},
		{boardDummy, designtest.BoardPortishead, "Trip hop", designtest.MinSec(49, 16), 30 * time.Hour, 1994, 11},
		{
			designtest.BoardMoonSafari, designtest.BoardAir, "Downtempo", designtest.MinSec(43, 46), 40 * time.Hour,
			1998, 10,
		},
		{"Endtroducing.....", "DJ Shadow", "Instrumental hip hop", designtest.MinSec(63, 3), daysAgo(3), 1996, 13},
		{"In Rainbows", BoardRadiohead, "Art rock", designtest.MinSec(42, 39), daysAgo(8), 2007, 10},
		{"Kid A", BoardRadiohead, "Electronic", designtest.MinSec(49, 56), daysAgo(10), 2000, 10},
		{"Donuts", "J Dilla", "Instrumental hip hop", designtest.MinSec(43, 16), daysAgo(15), 2006, 31},
		{"Since I Left You", "The Avalanches", "Plunderphonics", designtest.MinSec(60, 5), daysAgo(18), 2000, 18},
		{
			"Selected Ambient Works 85–92", "Aphex Twin", "Ambient techno", designtest.MinSec(74, 26), daysAgo(22),
			1992, 13,
		},
		{"Music Has the Right to Children", AlbumsArtist, "IDM", designtest.MinSec(70, 44), daysAgo(35), 1998, 18},
		{"Blue Lines", designtest.BoardArtist, "Trip hop", designtest.MinSec(45, 1), daysAgo(40), 1991, 9},
		{"Homogenic", BoardBjork, "Art pop", designtest.MinSec(43, 35), daysAgo(50), 1997, 10},
		{"Ágætis byrjun", "Sigur Rós", "Post-rock", designtest.MinSec(71, 50), daysAgo(65), 1999, 10},
		{"Mm..Food", "MF DOOM", "Hip hop", designtest.MinSec(48, 51), daysAgo(70), 2004, 15},
		{"Vespertine", BoardBjork, "Art pop", designtest.MinSec(55, 39), daysAgo(80), 2001, 12},
		{"Geogaddi", AlbumsArtist, "IDM", designtest.MinSec(66, 7), daysAgo(95), 2002, 23},
		{"Hounds of Love", "Kate Bush", "Art pop", designtest.MinSec(47, 36), daysAgo(100), 1985, 12},
		{"Loveless", "My Bloody Valentine", "Shoegaze", designtest.MinSec(48, 36), daysAgo(125), 1991, 11},
		{"Ambient 1: Music for Airports", "Brian Eno", "Ambient", designtest.MinSec(48, 27), daysAgo(130), 1978, 4},
		{"The Low End Theory", "A Tribe Called Quest", "Hip hop", designtest.MinSec(48, 3), daysAgo(155), 1991, 14},
		{"Untrue", "Burial", "UK garage", designtest.MinSec(50, 42), daysAgo(185), 2007, 13},
		{"Discovery", "Daft Punk", "French house", designtest.MinSec(60, 50), daysAgo(190), 2001, 14},
		{"Heaven or Las Vegas", "Cocteau Twins", "Dream pop", designtest.MinSec(37, 47), daysAgo(215), 1990, 10},
		{"Pink Moon", boardNickDrake, "Folk", designtest.MinSec(28, 22), daysAgo(245), 1972, 11},
		{"Kind of Blue", "Miles Davis", "Jazz", designtest.MinSec(45, 44), daysAgo(277), 1959, 5},
		{"OK Computer", BoardRadiohead, "Art rock", designtest.MinSec(53, 21), daysAgo(282), 1997, 12},
		{"Maxinquaye", "Tricky", "Trip hop", designtest.MinSec(57, 50), daysAgo(290), 1995, 12},
		{"Illmatic", "Nas", "Hip hop", designtest.MinSec(39, 51), daysAgo(307), 1994, 10},
		{"Treasure", "Cocteau Twins", "Dream pop", designtest.MinSec(41, 8), daysAgo(310), 1984, 10},
		{"Richard D. James Album", "Aphex Twin", "IDM", designtest.MinSec(32, 57), daysAgo(315), 1996, 10},
		{"Takk...", "Sigur Rós", "Post-rock", designtest.MinSec(65, 41), daysAgo(320), 2005, 11},
		{"Souvlaki", "Slowdive", "Shoegaze", designtest.MinSec(40, 22), daysAgo(325), 1993, 10},
		{"Homework", "Daft Punk", "French house", designtest.MinSec(73, 53), daysAgo(337), 1997, 16},
		{"Madvillainy", "Madvillain", "Hip hop", designtest.MinSec(46, 23), daysAgo(340), 2004, 22},
		{"Bryter Layter", boardNickDrake, "Folk", designtest.MinSec(39, 13), daysAgo(345), 1971, 10},
		{"Another Green World", "Brian Eno", "Art rock", designtest.MinSec(41, 31), daysAgo(350), 1975, 14},
		{"Felt Mountain", "Goldfrapp", "Downtempo", designtest.MinSec(40, 41), daysAgo(355), 2000, 9},
		{"Time Out", "The Dave Brubeck Quartet", "Jazz", designtest.MinSec(38, 28), daysAgo(358), 1959, 7},
		{"Leftism", "Leftfield", "Electronic", designtest.MinSec(70, 16), daysAgo(362), 1995, 11},
	}

	rows := make([]listedAlbum, 0, len(named))
	for i := range named {
		rows = append(rows, listedAlbum{
			title: named[i].title, artist: named[i].artist, length: named[i].length, year: named[i].year,
		})
	}

	albums := listing(source.LocalKey, AlbumsCount, 0, rows)
	for i := range named {
		albums[i].Genre, albums[i].Tracks = named[i].genre, named[i].tracks
		albums[i].Added = BoardNow().Add(-named[i].age)
	}

	return albums
}

// BoardNow returns the time the design boards count from, such as the Albums boards' added times.
//
// Returns:
//   - [time.Time]: the time.
func BoardNow() time.Time {
	return time.Date(2026, time.October, 9, 12, 0, 0, 0, time.UTC)
}

// daysAgo returns an age of n days and five hours, so the board's added times stay clear of the
// boundaries between their units.
//
// Parameters:
//   - n: the days.
//
// Returns:
//   - [time.Duration]: the age.
func daysAgo(n int) time.Duration {
	return time.Duration(n)*day + 5*time.Hour
}
