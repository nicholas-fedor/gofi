// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
)

// The boards' theme files serve the TUI as its theme files.
var _ assembly.ThemeStorer = (*settingstest.ThemeFiles)(nil)

// ListingBrowser returns a browser of length filler albums of the source with key, which reports
// total.
//
// Parameters:
//   - key: the key of the source, which every album has.
//   - length: how many albums the listing holds.
//   - total: the total Albums reports, or [catalog.TotalUnknown].
//
// Returns:
//   - *library.AlbumsBrowser: the browser.
func ListingBrowser(key string, length, total int) *library.AlbumsBrowser {
	return &library.AlbumsBrowser{
		Err: nil, ByArtist: nil, Listing: library.AlbumListing(key, length), Tracks: nil, Queries: nil,
		AlbumCtxErrs: nil, Refs: nil, TrackCtxErrs: nil, Total: total, FailFrom: 0, Slow: 0, Counted: false,
	}
}

// Over returns the sources of the browsers, in order. The local files come first and then servers
// named server 1 on, keyed server:1 on. Each takes the capabilities its browser has, such as
// listing artists or a refresh.
//
// Every source has a searcher, one that finds nothing for a browser that does not search. The local
// files return each track's Ref as its file.
//
// Parameters:
//   - browsers: the browsers, the local files' first.
//
// Returns:
//   - []source.Connection: the sources.
func Over(browsers ...source.Browser) []source.Connection {
	srcs := make([]source.Connection, 0, len(browsers))

	for i, browser := range browsers {
		key, name := source.LocalKey, "Local"
		if i > 0 {
			key, name = "server:"+strconv.Itoa(i), "server "+strconv.Itoa(i)
		}

		// The capabilities come from the browser alone, before the source has a searcher.
		conn := library.WithCapabilities(&source.Connection{
			Player: source.Player{}, Browser: browser, Artists: nil, Tracks: nil, Lists: nil, Searcher: nil,
			Link: nil, Art: nil, Avail: nil, File: nil, Genres: nil, Decades: nil, Refresh: nil, Mirror: nil,
			Stars:  nil,
			Editor: nil, Check: nil, Test: nil, ServiceStatus: nil, Err: nil,
			Key: key, Revision: 0, Since: time.Time{}, Name: name, Kind: key,
			Label: "", Host: "", Sorts: nil, Reversible: nil, ArtistSorts: nil, TrackSorts: nil, PlayCount: nil,
			Lyrics: nil, PlaylistSorts: nil, Status: source.StatusUnchecked, InSearch: true, PlaylistsOnly: false,
			Paging: catalog.Paging{Rows: 0, Local: i == 0},
		})

		conn.Searcher = &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}
		if searcher, ok := browser.(source.Searcher); ok {
			conn.Searcher = searcher
		}

		// The local files return a track's Ref as its file.
		if key == source.LocalKey {
			conn.File = func(ref string) string { return ref }
		}

		srcs = append(srcs, conn)
	}

	return srcs
}
