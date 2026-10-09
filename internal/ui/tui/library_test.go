// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"strconv"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// browsingModel builds an 80x24 model over the browsers, without sending it a window size, so
// nothing is loaded. The first browser is the local files and the others are servers named
// "server 1" on, in order. A mock controller with no expectations drives it.
//
// Parameters:
//   - t: the test.
//   - browsers: the browsers of the sources, in display order.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
func browsingModel(t *testing.T, browsers ...*fakeBrowser) (*Model, *mocks.MockControls) {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	lineup := make([]Source, 0, len(browsers))
	for i, browser := range browsers {
		key, name := local.Name, localName
		if i > 0 {
			key, name = "server:"+strconv.Itoa(i), "server "+strconv.Itoa(i)
		}

		lineup = append(lineup, Source{
			Browser: browser, Searcher: nil, Err: nil, Key: key, Name: name, Kind: key,
			Status: StatusUnchecked, InSearch: true,
		})
	}

	ctrl := mocks.NewMockControls(t)
	m := NewModel(t.Context(), ctrl, &Options{
		Sources:    lineup,
		Themes:     themes,
		Theme:      "gofi",
		Appearance: "dark",
		Log:        zerolog.Nop(),
	})

	return m, ctrl
}

// drain runs cmd and every command the messages it delivers start, feeding each message to m,
// until no command is left. It unpacks batches, as the program would.
//
// Parameters:
//   - t: the test.
//   - m: the model that receives the messages.
//   - cmd: the first command, or nil.
func drain(t *testing.T, m *Model, cmd tea.Cmd) {
	t.Helper()

	queue := []tea.Cmd{cmd}

	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case nil:
			// The command delivered nothing.
		case tea.BatchMsg:
			queue = append(queue, msg...)
		default:
			_, follow := m.Update(msg)
			queue = append(queue, follow)
		}
	}
}

// pressAndLoad sends a key and runs every command it starts, feeding their messages back to m,
// so the pages the key asks for land.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//   - key: the key press.
func pressAndLoad(t *testing.T, m *Model, key tea.KeyPressMsg) {
	t.Helper()

	_, cmd := m.Update(key)
	drain(t, m, cmd)
}

// TestAskAlbums covers the command asking for one page at its offset under the context it is
// given, and delivering the page with its generation, source and index, or the wrapped error.
func TestAskAlbums(t *testing.T) {
	t.Parallel()

	browser := listingBrowser(local.Name, 250, 250)
	src := Source{
		Browser: browser, Searcher: nil, Err: nil, Key: local.Name, Name: localName, Kind: local.Name,
		Status: StatusConnected, InSearch: true,
	}

	third := sources.AlbumQuery{Artist: "", Offset: 200, Limit: 100}

	msg, ok := askAlbums(t.Context(), 7, &src, 2, third)().(albumPageMsg)
	require.True(t, ok)
	require.NoError(t, msg.err)
	assert.Equal(t, uint64(7), msg.gen)
	assert.Equal(t, local.Name, msg.key)
	assert.Equal(t, 2, msg.index)
	assert.Len(t, msg.page.Items, 50, "the last page is short")
	assert.Equal(t, []sources.AlbumQuery{third}, browser.queries)
	assert.Equal(t, []error{nil}, browser.albumCtxErrs)

	browser.err = errRefused

	first := sources.AlbumQuery{Artist: "", Offset: 0, Limit: 100}

	msg, ok = askAlbums(t.Context(), 7, &src, 0, first)().(albumPageMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errRefused)
}

// TestAlbumItems covers an album's tracks becoming queue items in order, carrying their
// source and ref, and a failure to list them being wrapped.
func TestAlbumItems(t *testing.T) {
	t.Parallel()

	browser := listingBrowser("navidrome:3", 1, 1)
	browser.tracks = []sources.Track{
		{
			Source: "navidrome:3", Ref: "t1", Title: "Angel", Artist: "Massive Attack", Album: "Mezzanine", Year: 1998,
			Duration: mmss(6, 19),
		},
		{
			Source: "navidrome:3", Ref: "t2", Title: "Risingson", Artist: "Massive Attack", Album: "Mezzanine",
			Year: 1998, Duration: mmss(4, 58),
		},
	}

	items, err := albumItems(t.Context(), browser, "al-1")
	require.NoError(t, err)
	assert.Equal(t, []playback.Item{browser.tracks[0].Item(), browser.tracks[1].Item()}, items)
	assert.Equal(t, []string{"al-1"}, browser.refs)

	browser.err = errRefused

	_, err = albumItems(t.Context(), browser, "al-1")
	require.ErrorIs(t, err, errRefused)
}

// TestNoLoadBeforeResize covers Init asking no source for anything, so gofi contacts no server
// at startup and loads nothing until it knows its window size.
func TestNoLoadBeforeResize(t *testing.T) {
	t.Parallel()

	files, server := listingBrowser(local.Name, 10, 10), listingBrowser("server:1", 10, 10)
	m, _ := browsingModel(t, files, server)

	assert.Nil(t, m.Init())
	assert.Empty(t, files.queries)
	assert.Empty(t, server.queries)

	length, more := m.view.albums.length()
	assert.Zero(t, length)
	assert.True(t, more)
	assert.Equal(t, localName, m.view.source)
}

// TestResizeLoadsFirstPage covers the first window size asking the local files for the first
// page under a live context, the page landing with its total, the source counting as
// connected, and a second resize asking for nothing more.
func TestResizeLoadsFirstPage(t *testing.T) {
	t.Parallel()

	files, server := listingBrowser(local.Name, 40, 40), listingBrowser("server:1", 10, 10)
	m, _ := browsingModel(t, files, server)

	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	drain(t, m, cmd)

	assert.Equal(t, []sources.AlbumQuery{{Artist: "", Offset: 0, Limit: defaultPageSize}}, files.queries)
	assert.Equal(t, []error{nil}, files.albumCtxErrs)
	assert.Empty(t, server.queries, "no server is asked until it is chosen")

	length, more := m.view.albums.length()
	assert.Equal(t, 40, length)
	assert.False(t, more)

	src, ok := m.lineup.active()
	require.True(t, ok)
	assert.Equal(t, StatusConnected, src.Status)

	_, cmd = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	assert.Nil(t, cmd, "the loaded page covers the larger window")
}

// TestScrollPrefetches covers moving the cursor near the end of the loaded rows asking for the
// next page before the cursor reaches it, and only once.
func TestScrollPrefetches(t *testing.T) {
	t.Parallel()

	files := listingBrowser(local.Name, 450, 450)
	m, _ := browsingModel(t, files)

	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	drain(t, m, cmd)

	for range 3 {
		pressAndLoad(t, m, tea.KeyPressMsg{Code: tea.KeyPgDown})
	}

	assert.Equal(t, 39, m.view.albumList.cursor)
	assert.Equal(t, []int{0, 100}, files.offsets(), "row 39 plus the prefetch reaches the second page")

	pressAndLoad(t, m, keyRune('j'))
	assert.Equal(t, []int{0, 100}, files.offsets(), "a loaded page is not asked for again")
}

// TestSwitchDropsStalePages covers a source switch canceling the requests of the source before
// it, and its late pages being dropped: one from the old generation, and one that claims the
// new generation but comes from another source. The new source's own page lands.
func TestSwitchDropsStalePages(t *testing.T) {
	t.Parallel()

	files, server := listingBrowser(local.Name, 40, 40), listingBrowser("server:1", 30, 30)
	m, _ := browsingModel(t, files, server)

	_, old := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	require.NotNil(t, old)

	_, fresh := m.Update(keyRune(']'))
	require.NotNil(t, fresh)
	assert.Equal(t, "server 1", m.view.source)

	stale := old()
	require.ErrorIs(t, files.albumCtxErrs[0], context.Canceled, "the switch canceled the old request")

	_, cmd := m.Update(stale)
	assert.Nil(t, cmd)

	_, gen := m.lineup.generation()
	_, cmd = m.Update(albumPageMsg{
		err: nil, key: local.Name, page: listingPage(files.listing, 0, 40), index: 0, gen: gen,
	})
	assert.Nil(t, cmd)

	length, more := m.view.albums.length()
	assert.Zero(t, length, "neither stale page landed")
	assert.True(t, more)

	drain(t, m, fresh)

	album, ok := m.view.albums.row(0)
	require.True(t, ok)
	assert.Equal(t, "server:1", album.Source)
	assert.Equal(t, []error{nil}, server.albumCtxErrs)

	pressAndLoad(t, m, keyRune('['))
	assert.Equal(t, localName, m.view.source)
	assert.Equal(t, []error{context.Canceled, nil}, files.albumCtxErrs, "switching back asks again")
}

// TestLoadFailure covers a source that fails its first page: the list shows the error row, the
// source counts as offline, and moving the cursor asks for nothing more.
func TestLoadFailure(t *testing.T) {
	t.Parallel()

	files, server := listingBrowser(local.Name, 40, 40), listingBrowser("server:1", 30, 30)
	server.err = errRefused

	m, _ := browsingModel(t, files, server)

	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	drain(t, m, cmd)
	pressAndLoad(t, m, keyRune(']'))

	require.ErrorIs(t, m.view.albums.err, errRefused)

	src, ok := m.lineup.active()
	require.True(t, ok)
	assert.Equal(t, StatusOffline, src.Status)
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
	assert.Nil(t, m.playAlbum())
	assert.Nil(t, m.switchSource(m.lineup.next))
}

// TestPageReports covers the outcome of every page of albums that lands setting the status of
// its source, and the total of a listing that tells it becoming the source's count. A canceled
// page, a page from an old generation and a page of another source say nothing.
func TestPageReports(t *testing.T) {
	t.Parallel()

	signIn := fmt.Errorf("load albums: %w", remote.ErrSignIn)
	refused := fmt.Errorf("load albums: %w", errRefused)
	canceled := fmt.Errorf("load albums: %w", context.Canceled)

	// tests lists each page outcome with the status and count the server should end up with.
	tests := []struct {
		// err is the page's error.
		err error
		// name names the case.
		name string
		// key is the key of the source the page claims.
		key string
		// total is the total the page reports.
		total int
		// count is the count the server should end with.
		count int
		// want is the status the server should end with.
		want Status
		// stale is whether the page carries the generation before the current one.
		stale bool
		// counted is whether the server's count should be known.
		counted bool
	}{
		{name: "success with a total", key: "server:1", total: 30, want: StatusConnected, count: 30, counted: true},
		{name: "success without a total", key: "server:1", total: sources.TotalUnknown, want: StatusConnected},
		{name: "refused credentials", key: "server:1", err: signIn, want: StatusSignIn},
		{name: "other failure", key: "server:1", err: refused, want: StatusOffline},
		{name: "canceled", key: "server:1", err: canceled, want: StatusUnchecked},
		{name: "old generation", key: "server:1", total: 30, stale: true, want: StatusUnchecked},
		{name: "another source", key: local.Name, total: 30, want: StatusUnchecked},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := listingBrowser("server:1", 150, 150)
			m, _ := browsingModel(t, listingBrowser(local.Name, 0, 0), server)

			require.True(t, m.lineup.next())

			m.view.albums.missing(0, compactListRows(24))

			_, gen := m.lineup.generation()
			if tt.stale {
				gen--
			}

			m.Update(albumPageMsg{
				err: tt.err, key: tt.key, page: listingPage(server.listing, 0, tt.total), index: 0, gen: gen,
			})

			src, ok := m.lineup.active()
			require.True(t, ok)
			assert.Equal(t, tt.want, src.Status)

			count, counted := m.lineup.total("server:1")
			assert.Equal(t, tt.counted, counted)
			assert.Equal(t, tt.count, count)
		})
	}
}
