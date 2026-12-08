// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	"context"
	"slices"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
)

// TabNumber is one of the library sections in the tab strip.
type TabNumber int

// Tab is one tab of the strip and the sidebar: what it is called, and what the sidebar counts while
// it shows.
type Tab struct {
	// Title is the tab's name in the strip, the sidebar and the breadcrumb.
	Title string
	// Icon is the glyph the sidebar shows before the name, or "" for none.
	Icon string
	// Find is the kind of match a find in the view searches for, when Finds is true.
	Find catalog.Kind
	// Count is what the sidebar counts for each source while the view shows.
	Count sourcelist.CountKind
	// Number is the tab.
	Number TabNumber
	// Finds reports whether the view has a find.
	Finds bool
	// Browses reports whether the tab's view lists the active source. A new generation opens
	// such a view again while it shows.
	Browses bool
}

// Scanner scans the music folders of the running gofi, as gofi local scan does over the socket,
// and tells the TUI how far the scan has come. Its calls run outside the update loop.
//
//nolint:iface // Declared with the tabs for the TUI, which scans through it for the Settings view.
type Scanner interface {
	// ScanLibrary indexes the music folders unless a scan runs already.
	ScanLibrary(ctx context.Context, progress func(found, total int)) (source.ScanResult, error)
}

// Tabs, in the order of the tab strip and the sidebar. Their number is the key that opens them.
const (
	// TabArtists browses artists.
	TabArtists TabNumber = iota + 1
	// TabAlbums lists albums.
	TabAlbums
	// TabTracks lists tracks.
	TabTracks
	// TabPlaylists lists the playlists of one source.
	TabPlaylists
	// TabQueue shows the play queue.
	TabQueue
	// TabRadio lists radio stations.
	TabRadio
	// TabSources lists music sources.
	TabSources
)

// Key returns the key that opens the tab.
//
// Returns:
//   - string: the tab's number.
func (t TabNumber) Key() string {
	return strconv.Itoa(int(t))
}

// TabFor returns the tab a key opens.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - TabNumber: the tab.
//   - bool: whether the key is the number of a tab.
func TabFor(key string) (TabNumber, bool) {
	at := slices.IndexFunc(AllTabs(), func(each TabNumber) bool { return each.Key() == key })
	if at < 0 {
		return 0, false
	}

	return AllTabs()[at], true
}

// AllTabs returns every tab in strip order, which is the order of their numbers.
//
// Returns:
//   - []TabNumber: the tabs.
func AllTabs() []TabNumber {
	every := make([]TabNumber, 0, int(TabSources))

	for each := TabArtists; each <= TabSources; each++ {
		every = append(every, each)
	}

	return every
}
