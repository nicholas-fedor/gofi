// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"errors"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// errPageFailed is the failure AlbumsBrowser reports for a page from its FailFrom on.
var errPageFailed = errors.New("page failed")

// BoardAlbums returns the local albums the design boards list, with the track counts, genres and
// added times the 120x36 and 200x50 boards show. Untitled albums pad the list up to the total the
// boards report.
//
// Returns:
//   - []catalog.Album: the albums.
//
//nolint:mnd // The albums are the boards' data.
func BoardAlbums() []catalog.Album {
	named := []designAlbum{
		{boardAlbum, boardArtist, "Trip hop", MinSec(63, 23), 150 * time.Minute, 1998, 11},
		{boardDummy, boardPortishead, "Trip hop", MinSec(49, 16), 30 * time.Hour, 1994, 11},
		{boardMoonSafari, boardAir, "Downtempo", MinSec(43, 46), 40 * time.Hour, 1998, 10},
		{"Endtroducing.....", "DJ Shadow", "Instrumental hip hop", MinSec(63, 3), daysAgo(3), 1996, 13},
		{"In Rainbows", boardRadiohead, "Art rock", MinSec(42, 39), daysAgo(8), 2007, 10},
		{"Kid A", boardRadiohead, "Electronic", MinSec(49, 56), daysAgo(10), 2000, 10},
		{"Donuts", "J Dilla", "Instrumental hip hop", MinSec(43, 16), daysAgo(15), 2006, 31},
		{"Since I Left You", "The Avalanches", "Plunderphonics", MinSec(60, 5), daysAgo(18), 2000, 18},
		{"Selected Ambient Works 85–92", "Aphex Twin", "Ambient techno", MinSec(74, 26), daysAgo(22), 1992, 13},
		{"Music Has the Right to Children", AlbumsArtist, "IDM", MinSec(70, 44), daysAgo(35), 1998, 18},
		{"Blue Lines", boardArtist, "Trip hop", MinSec(45, 1), daysAgo(40), 1991, 9},
		{"Homogenic", boardBjork, "Art pop", MinSec(43, 35), daysAgo(50), 1997, 10},
		{"Ágætis byrjun", "Sigur Rós", "Post-rock", MinSec(71, 50), daysAgo(65), 1999, 10},
		{"Mm..Food", "MF DOOM", "Hip hop", MinSec(48, 51), daysAgo(70), 2004, 15},
		{"Vespertine", boardBjork, "Art pop", MinSec(55, 39), daysAgo(80), 2001, 12},
		{"Geogaddi", AlbumsArtist, "IDM", MinSec(66, 7), daysAgo(95), 2002, 23},
		{"Hounds of Love", "Kate Bush", "Art pop", MinSec(47, 36), daysAgo(100), 1985, 12},
		{"Loveless", "My Bloody Valentine", "Shoegaze", MinSec(48, 36), daysAgo(125), 1991, 11},
		{"Ambient 1: Music for Airports", "Brian Eno", "Ambient", MinSec(48, 27), daysAgo(130), 1978, 4},
		{"The Low End Theory", "A Tribe Called Quest", "Hip hop", MinSec(48, 3), daysAgo(155), 1991, 14},
		{"Untrue", "Burial", "UK garage", MinSec(50, 42), daysAgo(185), 2007, 13},
		{"Discovery", "Daft Punk", "French house", MinSec(60, 50), daysAgo(190), 2001, 14},
		{"Heaven or Las Vegas", "Cocteau Twins", "Dream pop", MinSec(37, 47), daysAgo(215), 1990, 10},
		{"Pink Moon", boardNickDrake, "Folk", MinSec(28, 22), daysAgo(245), 1972, 11},
		{"Kind of Blue", "Miles Davis", "Jazz", MinSec(45, 44), daysAgo(277), 1959, 5},
		{"OK Computer", boardRadiohead, "Art rock", MinSec(53, 21), daysAgo(282), 1997, 12},
		{"Maxinquaye", "Tricky", "Trip hop", MinSec(57, 50), daysAgo(290), 1995, 12},
		{"Illmatic", "Nas", "Hip hop", MinSec(39, 51), daysAgo(307), 1994, 10},
		{"Treasure", "Cocteau Twins", "Dream pop", MinSec(41, 8), daysAgo(310), 1984, 10},
		{"Richard D. James Album", "Aphex Twin", "IDM", MinSec(32, 57), daysAgo(315), 1996, 10},
		{"Takk...", "Sigur Rós", "Post-rock", MinSec(65, 41), daysAgo(320), 2005, 11},
		{"Souvlaki", "Slowdive", "Shoegaze", MinSec(40, 22), daysAgo(325), 1993, 10},
		{"Homework", "Daft Punk", "French house", MinSec(73, 53), daysAgo(337), 1997, 16},
		{"Madvillainy", "Madvillain", "Hip hop", MinSec(46, 23), daysAgo(340), 2004, 22},
		{"Bryter Layter", boardNickDrake, "Folk", MinSec(39, 13), daysAgo(345), 1971, 10},
		{"Another Green World", "Brian Eno", "Art rock", MinSec(41, 31), daysAgo(350), 1975, 14},
		{"Felt Mountain", "Goldfrapp", "Downtempo", MinSec(40, 41), daysAgo(355), 2000, 9},
		{"Time Out", "The Dave Brubeck Quartet", "Jazz", MinSec(38, 28), daysAgo(358), 1959, 7},
		{"Leftism", "Leftfield", "Electronic", MinSec(70, 16), daysAgo(362), 1995, 11},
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
