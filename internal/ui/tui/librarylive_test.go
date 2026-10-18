// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/local/watch"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// scanned lands a scan that changed the index in m, with every command it starts.
func scanned(t *testing.T, m *Model) {
	t.Helper()

	_, cmd := m.Update(libraryScannedMsg{err: nil, changed: true})
	drain(t, m, cmd)
}

// TestRelistLocalKeepsAlbum covers the local files listed again after a scan changed the index:
// an album added before the one under the cursor moves it down a row, and the cursor goes with
// its album, while the sidebar's count takes in the new album.
func TestRelistLocalKeepsAlbum(t *testing.T) {
	t.Parallel()

	browser := listingBrowser(sources.LocalKey, 30, 30)
	m, _ := tabsModel(t, 80, 24, browser)

	for range 5 {
		pressAndLoad(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	}

	require.Equal(t, 5, m.view.albums.Cursor())

	added := sources.Album{Source: sources.LocalKey, Ref: "new", Title: "New", Artist: "Artist", Year: 2026}
	browser.listing = append([]sources.Album{added}, browser.listing...)
	browser.total = 31

	scanned(t, m)

	album, ok := m.view.albums.Focused()
	require.True(t, ok)
	assert.Equal(t, "5", album.Ref, "the cursor stays on its album")
	assert.Equal(t, 6, m.view.albums.Cursor())

	total, ok := m.lineup.total(sources.LocalKey)
	require.True(t, ok)
	assert.Equal(t, 31, total)
}

// TestRelistLocalAlbumGone covers a scan that removed the album under the cursor: the cursor
// keeps its row, and nothing moves it once the pages around it have landed.
func TestRelistLocalAlbumGone(t *testing.T) {
	t.Parallel()

	browser := listingBrowser(sources.LocalKey, 30, 30)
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
// source: its listing stays as it is, the local files are counted for the sidebar, and a count
// that fails is logged.
func TestRelistLocalElsewhere(t *testing.T) {
	t.Parallel()

	files, server := listingBrowser(sources.LocalKey, 3, 3), listingBrowser("server:1", 4, 4)
	m, _ := tabsModel(t, 80, 24, files, server)

	pressAndLoad(t, m, tea.KeyPressMsg{Code: ']', Text: "]"})

	before := len(server.queries)
	files.total = 5

	scanned(t, m)

	assert.Len(t, server.queries, before, "the server is not listed again")

	total, ok := m.lineup.total(sources.LocalKey)
	require.True(t, ok)
	assert.Equal(t, 5, total)

	files.err = errFake

	scanned(t, m)

	total, _ = m.lineup.total(sources.LocalKey)
	assert.Equal(t, 5, total, "a failed count keeps the count")
	assert.Nil(t, m.relistLocal())
}

// TestLandLibrary covers the scans and the watch of the music folders reaching the Local card:
// a scan's percentage while it runs, its end, and the watch's status.
func TestLandLibrary(t *testing.T) {
	t.Parallel()

	m, _ := tabsModel(t, 80, 24, listingBrowser(sources.LocalKey, 3, 3))

	m.Update(scanProgressMsg{percent: 62, running: true})
	assert.Equal(t, sourcesview.LocalActivity{
		Folders: nil, Percent: 62, Poll: 0, Scanning: true, Watching: false, Missing: false,
	},
		m.view.sources.Local())

	m.Update(scanProgressMsg{percent: 100, running: false})
	m.Update(libraryWatchMsg{status: watch.Status{PollEvery: 15 * time.Minute, Watching: false, Missing: true}})
	assert.Equal(t, sourcesview.LocalActivity{
		Folders: nil, Percent: 100, Poll: 15, Scanning: false, Watching: false, Missing: true,
	},
		m.view.sources.Local())

	m.Update(libraryWatchMsg{status: watch.Status{PollEvery: 0, Watching: true, Missing: false}})
	assert.Equal(t, sourcesview.LocalActivity{
		Folders: nil, Percent: 100, Poll: 0, Scanning: false, Watching: true, Missing: false,
	},
		m.view.sources.Local())

	assert.False(t, m.landLibrary(stationsChangedMsg{}))
}

// TestWatchLibrary covers the watch the running gofi keeps of the music folders: it tells the TUI
// that it watches them, rescans them once through the indexer, which tells the TUI the index
// changed, and stops with its context.
func TestWatchLibrary(t *testing.T) {
	t.Parallel()

	db, cfg := settingsDB(t)
	tree := filepath.Join(t.TempDir(), "music")
	require.NoError(t, os.CopyFS(tree, os.DirFS(filepath.Join("..", "..", "sources", "local", "testdata", "music"))))

	sent := make(chan tea.Msg, 256)
	send := func(msg tea.Msg) { sent <- msg }
	indexer := local.NewIndexer(&local.IndexerOptions{
		DB: db, Settings: cfg, FFmpeg: nil, Log: nil, Progress: nil,
		Scanned: func(changed bool) { send(libraryScannedMsg{err: nil, changed: changed}) },
	})
	require.NoError(t, indexer.KeepFolders(t.Context(), []string{tree}))

	log := zerolog.Nop()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() {
		defer close(done)

		watchLibrary(ctx, cfg, indexer, send, &log)
	}()

	// await waits for want among the messages sent.
	await := func(what string, want tea.Msg) {
		t.Helper()

		deadline := time.After(10 * time.Second)

		for {
			select {
			case msg := <-sent:
				if assert.ObjectsAreEqual(want, msg) {
					return
				}
			case <-deadline:
				t.Fatalf("no %s", what)
			}
		}
	}

	await("watch", libraryWatchMsg{status: watch.Status{
		Folders: []watch.Folder{{Root: tree, State: watch.FolderWatched}}, PollEvery: 0, Watching: true,
	}})
	await("startup rescan", libraryScannedMsg{err: nil, changed: true})

	cancel()
	<-done
}
