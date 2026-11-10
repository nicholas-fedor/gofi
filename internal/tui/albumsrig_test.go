// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"regexp"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
)

// TestNoLoadBeforeResize covers Init asking no server for anything, so gofi contacts no server at
// startup and loads nothing until it knows its window size. It only counts the local files from
// their index, one row of their albums. That way the sidebar counts them in every view.
func TestNoLoadBeforeResize(t *testing.T) {
	t.Parallel()

	files, server := listingBrowser(source.LocalKey, 10, 10), listingBrowser("server:1", 10, 10)
	m, _ := browsingModel(t, files, server)

	drain(t, m, m.Init())
	assert.Equal(t, []catalog.AlbumQuery{{Artist: "", Offset: 0, Limit: 1, Sort: catalog.SortAdded}}, files.queries)
	assert.Empty(t, server.queries)

	count, counted := m.follower.Total(source.LocalKey)
	assert.True(t, counted)
	assert.Equal(t, 10, count, "the local files count their albums from the start")

	length, more := m.view.albums.Length()
	assert.Zero(t, length)
	assert.True(t, more)
	assert.Equal(t, localName, m.view.albums.Source())
}

// TestResizeLoadsFirstPage covers the first window size asking the local files for the first page
// under a live context. The page lands with its total, and the source counts as connected. A second
// resize asks for nothing more.
func TestResizeLoadsFirstPage(t *testing.T) {
	t.Parallel()

	files, server := listingBrowser(source.LocalKey, 40, 40), listingBrowser("server:1", 10, 10)
	m, _ := browsingModel(t, files, server)

	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	drain(t, m, cmd)

	assert.Equal(t, []catalog.AlbumQuery{{Artist: "", Offset: 0, Limit: paging.DefaultPageSize}}, files.queries)
	assert.Equal(t, []error{nil}, files.albumCtxErrs)
	assert.Empty(t, server.queries, "no server is asked until it is chosen")

	length, more := m.view.albums.Length()
	assert.Equal(t, 40, length)
	assert.False(t, more)

	src, ok := m.lineup.Active()
	require.True(t, ok)
	assert.Equal(t, source.StatusConnected, src.Status)

	_, cmd = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	assert.Nil(t, cmd, "the loaded page covers the larger window")
}

// TestScrollPrefetches covers moving the cursor near the end of the loaded rows asking for the
// next page before the cursor reaches it, and only once.
func TestScrollPrefetches(t *testing.T) {
	t.Parallel()

	files := listingBrowser(source.LocalKey, 450, 450)
	m, _ := browsingModel(t, files)

	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	drain(t, m, cmd)

	for range 3 {
		pressAndLoad(t, m, tea.KeyPressMsg{Code: tea.KeyPgDown})
	}

	assert.Equal(t, 39, m.view.albums.Cursor())
	assert.Equal(t, []int{0, 100}, files.offsets(), "row 39 plus the prefetch reaches the second page")

	pressAndLoad(t, m, keyRune('j'))
	assert.Equal(t, []int{0, 100}, files.offsets(), "a loaded page is not asked for again")
}

// TestSwitchDropsStalePages covers a source switch canceling the requests of the source before
// it, and its late page from the old generation being dropped. The new source's own page lands.
func TestSwitchDropsStalePages(t *testing.T) {
	t.Parallel()

	files, server := listingBrowser(source.LocalKey, 40, 40), listingBrowser("server:1", 30, 30)
	m, _ := browsingModel(t, files, server)

	_, old := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	require.NotNil(t, old)

	_, ask := m.Update(keyRune(']'))
	require.NotNil(t, ask, "] asks the TUI for the next source")

	_, fresh := m.Update(ask())
	require.NotNil(t, fresh)
	assert.Equal(t, "server 1", m.view.albums.Source())

	stale := old()
	require.ErrorIs(t, files.albumCtxErrs[0], context.Canceled, "the switch canceled the old request")

	_, cmd := m.Update(stale)
	assert.Nil(t, cmd)

	length, more := m.view.albums.Length()
	assert.Zero(t, length, "the stale page did not land")
	assert.True(t, more)

	drain(t, m, fresh)

	row, ok := m.view.albums.Focused()
	album := row.Album
	require.True(t, ok)
	assert.Equal(t, "server:1", album.Source)
	assert.Equal(t, []error{nil}, server.albumCtxErrs)

	pressAndLoad(t, m, keyRune('['))
	assert.Equal(t, localName, m.view.albums.Source())
	assert.Equal(t, []error{context.Canceled, nil}, files.albumCtxErrs, "switching back asks again")
}

// TestLoadFailure covers a source that fails its first page. The list shows the error row, and the
// source counts as offline. Moving the cursor asks for nothing more.
func TestLoadFailure(t *testing.T) {
	t.Parallel()

	files, server := listingBrowser(source.LocalKey, 40, 40), listingBrowser("server:1", 30, 30)
	server.err = errRefused

	m, _ := browsingModel(t, files, server)

	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	drain(t, m, cmd)
	pressAndLoad(t, m, keyRune(']'))

	src, ok := m.lineup.Active()
	require.True(t, ok)
	assert.Equal(t, source.StatusOffline, src.Status)
	assert.Contains(t, m.View().Content, "load failed")

	pressAndLoad(t, m, keyRune('j'))
	assert.Len(t, server.queries, 1, "a failed source is not asked again")
}

// TestNoSources covers a model without sources loading nothing and drawing an empty list.
func TestNoSources(t *testing.T) {
	t.Parallel()

	m, _ := browsingModel(t)

	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	assert.Nil(t, cmd)
	cmd, _ = m.view.albums.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Nil(t, m.switchSource(m.lineup.Next))
}

// TestEndKeyLoadsLastPage covers G with a known total moving the cursor to the last album and
// asking for the one page that holds it, skipping the pages between.
func TestEndKeyLoadsLastPage(t *testing.T) {
	t.Parallel()

	files := listingBrowser(source.LocalKey, 1090, 1090)
	m, _ := browsingModel(t, files)

	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	drain(t, m, cmd)

	length, _ := m.view.albums.Length()
	assert.Equal(t, 1090, length, "the last page is the eleventh")

	pressAndLoad(t, m, keyRune('G'))
	assert.Equal(t, 1089, m.view.albums.Cursor())
	assert.Equal(t, []int{0, 1000}, files.offsets(), "one request, at the last offset")

	row, ok := m.view.albums.Focused()
	album := row.Album
	assert.True(t, ok)
	assert.Equal(t, "1089", album.Ref)
}

// TestAlbumActions covers A and a adding the album under the cursor to the queue. Both run under
// the root context, so a source switch after the key press does not cancel them. Each delivers a
// tracksMsg with the source and the generation of the key press. A failure to list the tracks comes
// back as its load error.
func TestAlbumActions(t *testing.T) {
	t.Parallel()

	m, ctrl, files := newCompactModel(t)
	files.tracks = []catalog.Track{{
		Source: source.LocalKey, Ref: "/m/1.flac", Title: "La femme d'argent", Artist: "Air", Album: "Moon Safari",
		Year: 1998, Duration: designtest.MinSec(7, 11),
	}}
	items := queue.Of(files.tracks)

	drain(t, m, clickAlbums(t, m.view.albums, albumsview.RowZone{Index: 2}))

	ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Twice()

	_, gen := m.lineup.Generation()
	_, play := m.Update(keyRune('A'))
	_, add := m.Update(keyRune('a'))

	require.NotNil(t, play)
	require.NotNil(t, add)

	pressAndLoad(t, m, keyRune(']'))

	done := tracksMsg{loadErr: nil, playErr: nil, key: source.LocalKey, gen: gen}
	assert.Equal(t, done, play())
	assert.Equal(t, done, add())
	assert.Equal(t, []string{"2", "2"}, files.refs, "Moon Safari is the third album")
	assert.Equal(t, []error{nil, nil}, files.trackCtxErrs, "the switch canceled neither")

	pressAndLoad(t, m, keyRune('['))

	drain(t, m, clickAlbums(t, m.view.albums, albumsview.RowZone{Index: 2}))
	files.err = errRefused

	msg, ok := press(t, m, keyRune('a')).(tracksMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.loadErr, errRefused)
	require.NoError(t, msg.playErr)
}

// TestAlbumActionsNeedAnAlbum covers enter and a doing nothing while the row under the cursor
// has not loaded.
func TestAlbumActionsNeedAnAlbum(t *testing.T) {
	t.Parallel()

	m, _ := browsingModel(t, listingBrowser(source.LocalKey, 5, 5))

	for _, key := range []string{keymap.Enter, keymap.Add} {
		cmd, _ := m.view.albums.Key(key, "")
		assert.Nil(t, cmd, key)
	}
}

// TestColumnZones covers the column titles that sort. Only the orders the active source offers take
// clicks. A server that offers recently added alone marks none of the narrower panels' titles. The
// widest panel's Added column lists in recently added.
func TestColumnZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.clickText(t, "server 1", 0)

	_, header := r.cellOf(t, "Length", 0)
	for col := layout.SidebarWidth; col < 120; col++ {
		_, sorts := r.tagAt(col, header).(albumsview.ColumnZone)
		assert.False(t, sorts, "column %d", col)
	}

	wide := newMouseRig(t, 200, 50)
	_, header = wide.cellOf(t, "Added", 0)

	col, _ := wide.cellIn(t, "Added", header, layout.SidebarWidth)
	assert.Equal(t, albumsview.ColumnZone{Order: catalog.SortAdded}, wide.tagAt(col, header))

	asked := len(wide.local.queries)
	wide.click(t, col, header)
	assert.Len(t, wide.local.queries, asked, "the order in use lists nothing again")

	col, _ = wide.cellIn(t, "Genre", header, layout.SidebarWidth)
	assert.Nil(t, wide.tagAt(col, header), "the genre names no order")
}

// TestViewToggleZones covers the List and Grid buttons: each shows its view, and a click on the
// view that already shows changes nothing.
func TestViewToggleZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)

	r.clickText(t, "≡ List", 0)
	assert.False(t, r.m.view.albums.GridOn())

	r.clickText(t, "▦ Grid", 0)
	r.clickText(t, "▦ Grid", 0)
	assert.True(t, r.m.view.albums.GridOn())

	r.clickText(t, "≡ List", 0)
	assert.False(t, r.m.view.albums.GridOn())
}

// TestListsShowEveryRowAfterGrowing covers the Albums list and grid after the window shrank and
// grew again, through the mini layout too. Each shows as many rows as fit, with no blank rows below
// its last row.
func TestListsShowEveryRowAfterGrowing(t *testing.T) {
	t.Parallel()

	m, _ := tabsModel(t, 80, 24, listingBrowser("local", 26, 26))
	pressAndLoad(t, m, keyCode(tea.KeyEnd))

	span := regexp.MustCompile(`\d+–\d+ of \d+`)

	// sizes lists the window sizes in turn, with the rows of the list each shows, or "" for the
	// mini layout, which shows no list.
	sizes := []struct {
		// width and height are the window size.
		width, height int
		// want is the footer's span of rows.
		want string
	}{
		{width: 120, height: 36, want: "2–26 of 26"},
		{width: 60, height: 12, want: ""},
		{width: 120, height: 36, want: "2–26 of 26"},
		{width: 80, height: 24, want: "14–26 of 26"},
		{width: 200, height: 50, want: "1–26 of 26"},
		{width: 80, height: 24, want: "14–26 of 26"},
		{width: 200, height: 50, want: "1–26 of 26"},
	}

	for _, size := range sizes {
		_, cmd := m.Update(tea.WindowSizeMsg{Width: size.width, Height: size.height})
		drain(t, m, cmd)

		assert.Equal(t, size.want, span.FindString(plainFrame(m)), "%dx%d", size.width, size.height)
	}

	pressAndLoad(t, m, keyRune('v'))
	require.True(t, m.view.albums.GridOn())

	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	drain(t, m, cmd)
	_, cmd = m.Update(tea.WindowSizeMsg{Width: 200, Height: 50})
	drain(t, m, cmd)

	// The grid at 200x50 shows three of its four card rows, seven cards to a row. So the cursor on the
	// last card scrolls by one row, not to the cursor's own row.
	assert.Equal(t, "8–26 of 26", span.FindString(plainFrame(m)), "the grid that grew fills its rows")
}
