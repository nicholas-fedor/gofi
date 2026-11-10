// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// scanned lands a scan that changed the index in m, with every command it starts.
func scanned(t *testing.T, m *Model) {
	t.Helper()

	_, cmd := m.Update(live.ScannedMsg{Err: nil, Changed: true})
	drain(t, m, cmd)
}

// TestRelistLocalKeepsAlbum covers the local files listed again after a scan changed the index. An
// album added before the one under the cursor moves it down a row, and the cursor goes with its
// album. The sidebar's count takes in the new album.
func TestRelistLocalKeepsAlbum(t *testing.T) {
	t.Parallel()

	browser := listingBrowser(source.LocalKey, 30, 30)
	m, _ := tabsModel(t, 80, 24, browser)

	for range 5 {
		pressAndLoad(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	}

	require.Equal(t, 5, m.view.albums.Cursor())

	added := catalog.Album{Source: source.LocalKey, Ref: "new", Title: "New", Artist: "Artist", Year: 2026}
	browser.listing = append([]catalog.Album{added}, browser.listing...)
	browser.total = 31

	scanned(t, m)

	row, ok := m.view.albums.Focused()
	album := row.Album
	require.True(t, ok)
	assert.Equal(t, "5", album.Ref, "the cursor stays on its album")
	assert.Equal(t, 6, m.view.albums.Cursor())

	total, ok := m.follower.Total(source.LocalKey)
	require.True(t, ok)
	assert.Equal(t, 31, total)
}

// TestRelistLocalAlbumGone covers a scan that removed the album under the cursor: the cursor
// keeps its row, and nothing moves it once the pages around it have landed.
func TestRelistLocalAlbumGone(t *testing.T) {
	t.Parallel()

	browser := listingBrowser(source.LocalKey, 30, 30)
	m, _ := tabsModel(t, 80, 24, browser)

	for range 3 {
		pressAndLoad(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	}

	browser.listing = append(browser.listing[:3:3], browser.listing[4:]...)
	browser.total = 29

	scanned(t, m)

	assert.Equal(t, 3, m.view.albums.Cursor(), "an album that is not near enough is given up on")
}

// TestRelistLocalElsewhere covers a scan that changed the index while a server is the active
// source. Its listing stays as it is, and the local files are counted for the sidebar. A count that
// fails is logged.
func TestRelistLocalElsewhere(t *testing.T) {
	t.Parallel()

	files, server := listingBrowser(source.LocalKey, 3, 3), listingBrowser("server:1", 4, 4)
	m, _ := tabsModel(t, 80, 24, files, server)

	pressAndLoad(t, m, tea.KeyPressMsg{Code: ']', Text: "]"})

	before := len(server.queries)
	files.total = 5

	scanned(t, m)

	assert.Len(t, server.queries, before, "the server is not listed again")

	total, ok := m.follower.Total(source.LocalKey)
	require.True(t, ok)
	assert.Equal(t, 5, total)

	files.err = errFake

	scanned(t, m)

	total, _ = m.follower.Total(source.LocalKey)
	assert.Equal(t, 5, total, "a failed count keeps the count")
	assert.Nil(t, m.relistLocal())
}

// TestLandLibrary covers the scans and the watch of the music folders reaching the Local card:
// a scan's percentage while it runs, its end, and the watch's status.
func TestLandLibrary(t *testing.T) {
	t.Parallel()

	m, _ := tabsModel(t, 80, 24, listingBrowser(source.LocalKey, 3, 3))

	m.Update(live.ScanProgressMsg{Percent: 62, Running: true})
	assert.Equal(t, sourcecard.LocalActivity{
		Folders: nil, Percent: 62, Poll: 0, Scanning: true, Watching: false, Missing: false,
	},
		m.view.sources.Local())

	m.Update(live.ScanProgressMsg{Percent: 100, Running: false})
	m.Update(live.WatchMsg{Status: source.WatchStatus{PollEvery: 15 * time.Minute, Watching: false, Missing: true}})
	assert.Equal(t, sourcecard.LocalActivity{
		Folders: nil, Percent: 100, Poll: 15, Scanning: false, Watching: false, Missing: true,
	},
		m.view.sources.Local())

	m.Update(live.WatchMsg{Status: source.WatchStatus{PollEvery: 0, Watching: true, Missing: false}})
	assert.Equal(t, sourcecard.LocalActivity{
		Folders: nil, Percent: 100, Poll: 0, Scanning: false, Watching: true, Missing: false,
	},
		m.view.sources.Local())

	assert.False(t, m.landLibrary(panel.ChangedMsg{Kind: changes.KindStations}))
}
