// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// mmss builds a duration from minutes and seconds.
func mmss(m, s int) time.Duration {
	return time.Duration(m)*time.Minute + time.Duration(s)*time.Second
}

// designState is the sample playback state the design boards show.
func designState() playback.State {
	// tracks lists the Mezzanine album tracks the design boards show, in queue order.
	tracks := []struct {
		title  string
		length time.Duration
	}{
		{"Dissolved Girl", mmss(6, 5)},
		{"Man Next Door", mmss(5, 55)},
		{"Black Milk", mmss(6, 20)},
		{"Mezzanine", mmss(5, 54)},
		{"Group Four", mmss(8, 13)},
		{"(Exchange)", mmss(4, 12)},
		{"Glory Box", mmss(5, 6)},
		{"Roads", mmss(5, 5)},
		{"Sour Times", mmss(4, 11)},
		{"La femme d’argent", mmss(7, 11)},
		{"Sexy Boy", mmss(4, 58)},
		{"Kelly Watch the Stars", mmss(3, 44)},
		{"All I Need", mmss(4, 28)},
	}

	queue := make([]playback.Entry, 0, len(tracks))
	for i, t := range tracks {
		queue = append(queue, playback.Entry{ID: uint64(i + 1), Item: playback.Item{
			Source:   "navidrome",
			Title:    t.title,
			Artist:   "Massive Attack",
			Album:    "Mezzanine",
			Year:     1998,
			Duration: t.length,
		}})
	}

	return playback.State{
		Queue:    queue,
		Current:  1,
		Position: mmss(2, 7),
		Duration: mmss(6, 5),
		Volume:   0.72,
		Status:   playback.StatusPlaying,
		Repeat:   playback.RepeatAll,
	}
}

// gofiPalette returns the palette of the first built-in theme, gofi dark, which the design
// renders use.
func gofiPalette(t *testing.T) *palette {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	p := newPalette(themes[0])

	return &p
}

// designAlbumCount is the number of albums the design boards report.
const designAlbumCount = 1284

// designAlbums returns the albums the design boards list, padded with untitled albums up to
// the total the boards report.
func designAlbums() []library.Album {
	named := []struct {
		title, artist, source string
		year                  int
		length                time.Duration
	}{
		{"Mezzanine", "Massive Attack", "navidrome", 1998, mmss(63, 23)},
		{"Dummy", "Portishead", "local", 1994, mmss(49, 16)},
		{"Moon Safari", "Air", "local", 1998, mmss(43, 46)},
		{"Endtroducing.....", "DJ Shadow", "navidrome", 1996, mmss(63, 3)},
		{"In Rainbows", "Radiohead", "jellyfin", 2007, mmss(42, 39)},
		{"Kid A", "Radiohead", "jellyfin", 2000, mmss(49, 56)},
		{"Donuts", "J Dilla", "local", 2006, mmss(43, 16)},
		{"Since I Left You", "The Avalanches", "plex", 2000, mmss(60, 5)},
		{"Selected Ambient Works 85–92", "Aphex Twin", "local", 1992, mmss(74, 26)},
		{"Music Has the Right to Children", "Boards of Canada", "navidrome", 1998, mmss(70, 44)},
		{"Blue Lines", "Massive Attack", "navidrome", 1991, mmss(45, 1)},
		{"Homogenic", "Björk", "jellyfin", 1997, mmss(43, 35)},
		{"Ágætis byrjun", "Sigur Rós", "local", 1999, mmss(71, 50)},
		{"Mm..Food", "MF DOOM", "plex", 2004, mmss(48, 51)},
	}

	albums := make([]library.Album, 0, designAlbumCount)
	for _, a := range named {
		albums = append(albums, library.Album{
			Added: time.Time{}, Artist: a.artist, Title: a.title, Source: a.source,
			Year: a.year, Tracks: 0, Duration: a.length,
		})
	}

	for len(albums) < designAlbumCount {
		albums = append(albums, library.Album{
			Added: time.Time{}, Artist: "Artist", Title: "Album", Source: "local",
			Year: 2000, Tracks: 0, Duration: time.Hour,
		})
	}

	return albums
}

// designView returns the TUI state each design board shows, chosen by its file name.
func designView(file string) view {
	vw := view{albums: nil, albumList: list{cursor: 0, offset: 0}, tab: tabAlbums, cursor: 0}

	if strings.HasPrefix(filepath.Base(file), "compact-albums") {
		vw.albums = designAlbums()
		// The boards highlight Moon Safari, the third album.
		vw.albumList.cursor = 2
	}

	return vw
}
