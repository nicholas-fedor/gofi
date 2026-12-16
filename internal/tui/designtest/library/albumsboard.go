// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// listedAlbum is an album as a design board lists it.
type listedAlbum struct {
	// title is the album name.
	title string
	// artist is the album artist.
	artist string
	// length is the album length.
	length time.Duration
	// year is the release year.
	year int
}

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

// Listings the Albums boards show.
const (
	// AlbumsCount is the number of albums the design boards report for the local files.
	AlbumsCount = 1046
	// AlbumsCursor is the album the Albums boards highlight. It is the third, Moon Safari.
	AlbumsCursor = 2
	// RowsLoadingTotal is the album count of the board whose second page is still loading.
	RowsLoadingTotal = 2104
	// PageFailedLoaded is how many albums have loaded on the board whose sixth page failed.
	PageFailedLoaded = 500
	// AlbumsArtist is the artist of the board of one artist's albums, whose name is also its local
	// Ref. It is Boards of Canada, as the search boards name it.
	AlbumsArtist = SearchArtist
	// BoardRadiohead is Radiohead, an artist of the Albums boards.
	BoardRadiohead = "Radiohead"
	// BoardBjork is Björk, an artist of the Albums boards.
	BoardBjork = "Björk"
	// boardNickDrake is Nick Drake, an artist of the Albums boards.
	boardNickDrake = "Nick Drake"
	// boardDummy is Portishead's Dummy, an album of the Albums boards.
	boardDummy = "Dummy"
)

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

// daysAgo returns an age of whole days and five hours. The five hours put the board's added
// times away from the boundaries between their units.
//
// Parameters:
//   - n: the days.
//
// Returns:
//   - [time.Duration]: the age.
func daysAgo(n int) time.Duration {
	return time.Duration(n)*day + 5*time.Hour
}

// AlbumListing returns length untitled albums of the source with key, as the filler rows of a
// board's listing. Each album has its row as its Ref.
//
// Parameters:
//   - key: the key of the source, which every album has.
//   - length: how many albums the listing holds.
//
// Returns:
//   - []catalog.Album: the listing.
func AlbumListing(key string, length int) []catalog.Album {
	return listing(key, length, 0, nil)
}

// ArtistAlbums returns the local albums of AlbumsArtist as the artist albums board lists them.
//
// Returns:
//   - []catalog.Album: the albums.
//
//nolint:mnd // The lengths and the years are the board's data.
func ArtistAlbums() []catalog.Album {
	named := []listedAlbum{
		{"Music Has the Right to Children", AlbumsArtist, designtest.MinSec(70, 44), 1998},
		{"In a Beautiful Place Out in the Country", AlbumsArtist, designtest.MinSec(29, 43), 2000},
		{"Geogaddi", AlbumsArtist, designtest.MinSec(66, 7), 2002},
		{"The Campfire Headphase", AlbumsArtist, designtest.MinSec(62, 12), 2005},
		{"Trans Canada Highway", AlbumsArtist, designtest.MinSec(28, 4), 2006},
		{"Tomorrow’s Harvest", AlbumsArtist, designtest.MinSec(62, 0), 2013},
	}

	return listing(source.LocalKey, len(named), 0, named)
}

// PageFailedAlbums returns the server's first five pages on the board whose sixth page failed.
// The board shows their last twelve albums.
//
// Returns:
//   - []catalog.Album: the albums.
//
//nolint:mnd // The lengths and the years are the board's data.
func PageFailedAlbums() []catalog.Album {
	return listing(designtest.ServerKey, PageFailedLoaded, 488, []listedAlbum{
		{"Unknown Pleasures", "Joy Division", designtest.MinSec(39, 24), 1979},
		{"Loveless", "My Bloody Valentine", designtest.MinSec(48, 36), 1991},
		{"Disintegration", "The Cure", designtest.MinSec(71, 47), 1989},
		{"Spiderland", "Slint", designtest.MinSec(39, 36), 1991},
		{"Doolittle", "Pixies", designtest.MinSec(38, 38), 1989},
		{"Hunky Dory", "David Bowie", designtest.MinSec(41, 50), 1971},
		{"Low", "David Bowie", designtest.MinSec(38, 26), 1977},
		{"Pink Moon", boardNickDrake, designtest.MinSec(28, 22), 1972},
		{"Blue", "Joni Mitchell", designtest.MinSec(36, 15), 1971},
		{"A Love Supreme", "John Coltrane", designtest.MinSec(33, 2), 1965},
		{"Maggot Brain", "Funkadelic", designtest.MinSec(36, 52), 1971},
		{"Horses", "Patti Smith", designtest.MinSec(43, 10), 1975},
	})
}

// RowsLoadingAlbums returns the server's first page on the board whose second page is still
// loading. The board shows its last six albums.
//
// Returns:
//   - []catalog.Album: the albums.
//
//nolint:mnd // The lengths and the years are the board's data.
func RowsLoadingAlbums() []catalog.Album {
	return listing(designtest.ServerKey, catalog.DefaultPageSize, 94, []listedAlbum{
		{"Protection", designtest.BoardArtist, designtest.MinSec(50, 13), 1994},
		{"Third", designtest.BoardPortishead, designtest.MinSec(49, 18), 2008},
		{"Tomorrow’s Harvest", AlbumsArtist, designtest.MinSec(62, 0), 2013},
		{"Talkie Walkie", designtest.BoardAir, designtest.MinSec(37, 36), 2004},
		{"The Private Press", "DJ Shadow", designtest.MinSec(59, 47), 2002},
		{"Amnesiac", BoardRadiohead, designtest.MinSec(43, 57), 2001},
	})
}

// listing returns a source's listing of albums, with the albums the board names starting at a row,
// and filler albums in every other row. Each album's ref is its row, and its artist's ref is the
// artist's name, as the local files' index files it.
//
// Parameters:
//   - key: the key of the source, which every album has.
//   - length: how many albums the listing holds.
//   - at: the row of the first named album.
//   - named: the albums the board names, in order.
//
// Returns:
//   - []catalog.Album: the listing.
func listing(key string, length, at int, named []listedAlbum) []catalog.Album {
	albums := make([]catalog.Album, 0, length)

	for i := range length {
		album := fillerAlbum(key, i)
		if i >= at && i-at < len(named) {
			named := named[i-at]

			album.Title, album.Artist, album.ArtistRef = named.title, named.artist, named.artist
			album.Year, album.Duration = named.year, named.length
		}

		albums = append(albums, album)
	}

	return albums
}

// fillerAlbum returns the filler album at a row of a source's listing. Its ref is its row, and its
// artist's ref is the artist's name, as the local files' index files it.
//
// Parameters:
//   - key: the key of the source.
//   - index: the row.
//
// Returns:
//   - catalog.Album: the album.
//
//nolint:mnd // The filler's length and year are the boards' data.
func fillerAlbum(key string, index int) catalog.Album {
	return catalog.Album{
		Added: time.Time{}, Source: key, Ref: strconv.Itoa(index), Title: "Album", SortTitle: "", Artist: "Artist",
		ArtistRef: "Artist", Genre: "", Year: 2000, Tracks: 0, Duration: time.Hour,
	}
}
