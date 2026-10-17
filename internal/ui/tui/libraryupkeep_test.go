// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/local/watch"
)

// TestScanMeter covers how far a whole scan has come: once as it starts, once per change of
// its percentage, and once as it ends, with each step handed on, and a count that found no file
// at the end at once.
func TestScanMeter(t *testing.T) {
	t.Parallel()

	var (
		sent  []tea.Msg
		steps int
	)

	meter := newScanMeter(func(msg tea.Msg) { sent = append(sent, msg) }, func(int, int) { steps++ })

	meter.begin()
	meter.step(1, 3)
	meter.step(1, 3)
	meter.step(3, 3)
	meter.step(4, 3)
	meter.end()

	assert.Equal(t, []tea.Msg{
		scanProgressMsg{percent: 0, running: true},
		scanProgressMsg{percent: 33, running: true},
		scanProgressMsg{percent: 100, running: true},
		scanProgressMsg{percent: 100, running: false},
	}, sent)
	assert.Equal(t, 4, steps)

	sent = nil
	meter = newScanMeter(func(msg tea.Msg) { sent = append(sent, msg) }, nil)

	meter.begin()
	meter.step(0, 0)
	assert.Equal(t, scanProgressMsg{percent: 100, running: true}, sent[len(sent)-1])
}

// TestLibraryUpkeep covers the rescans the watch asks for: a whole rescan that indexes the
// folder tells the TUI how far it came and that the index changed, and logs its counts with the
// files that failed, each failure at debug, one that finds nothing new says nothing changed, a
// rescan of a folder that went away tells the TUI the index changed, a failed rescan returns its
// error, and the watch's status reaches the TUI.
func TestLibraryUpkeep(t *testing.T) {
	t.Parallel()

	setup, _, tree := setupFixture(t)

	var (
		sent []tea.Msg
		logs bytes.Buffer
	)

	log := zerolog.New(&logs)
	upkeep := &libraryUpkeep{admin: setup, send: func(msg tea.Msg) { sent = append(sent, msg) }, log: &log}

	missing, err := upkeep.ScanAll(t.Context(), []string{tree})
	require.NoError(t, err)
	assert.Empty(t, missing)
	assert.Equal(t, scanProgressMsg{percent: 0, running: true}, sent[0])
	assert.Equal(t, libraryScannedMsg{err: nil, changed: true}, sent[len(sent)-1])
	assert.Contains(t, logs.String(), "rescanned the music folders")
	assert.Contains(t, logs.String(), `"failed":1`, "the fixture's broken flac")
	assert.Contains(t, logs.String(), `"level":"warn"`, "a full rescan's failures show at the default level")
	assert.Contains(t, logs.String(), "could not index a file")
	assert.Contains(t, logs.String(), "broken.flac")

	sent = nil

	_, err = upkeep.ScanAll(t.Context(), []string{tree})
	require.NoError(t, err)
	assert.NotContains(t, sent, libraryScannedMsg{err: nil, changed: true}, "nothing changed")

	sent = nil

	require.NoError(t, os.RemoveAll(filepath.Join(tree, "Björk")))
	missing, err = upkeep.ScanDirs(t.Context(), tree, []string{filepath.Join(tree, "Björk")})
	require.NoError(t, err)
	assert.Empty(t, missing)
	assert.Equal(t, []tea.Msg{libraryScannedMsg{err: nil, changed: true}}, sent)

	gone := filepath.Join(filepath.Dir(tree), "unmounted")

	missing, err = upkeep.ScanDirs(t.Context(), gone, []string{gone})
	require.NoError(t, err)
	assert.Equal(t, []string{gone}, missing, "a folder that cannot be opened is missing")

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	require.True(t, setup.scanning.take())
	_, err = upkeep.ScanAll(canceled, []string{tree})
	require.ErrorIs(t, err, context.Canceled)

	_, err = upkeep.ScanDirs(canceled, tree, []string{tree})
	require.ErrorIs(t, err, context.Canceled)
	setup.scanning.done()

	sent = nil

	upkeep.report(watch.Status{PollEvery: 0, Watching: true})
	assert.Equal(t, []tea.Msg{libraryWatchMsg{status: watch.Status{PollEvery: 0, Watching: true}}}, sent)

	logs.Reset()
	upkeep.logFailures(&local.Result{Errors: []error{os.ErrPermission}, Missing: nil, Failed: 4}, zerolog.WarnLevel)
	assert.Contains(t, logs.String(), os.ErrPermission.Error())
	assert.Contains(t, logs.String(), `"level":"warn"`, "a full rescan's failures show at the default level")
	assert.Contains(t, logs.String(), `"more":3`, "the failures past the errors the result keeps")

	assert.False(t, changedIndex(&local.Result{Errors: nil, Missing: nil, Unchanged: 3}))
	assert.True(t, changedIndex(&local.Result{Errors: nil, Missing: nil, Removed: 1}))
}

// TestKeepLibrary covers the watch the running gofi keeps of the music folders: it reports
// that it watches them, rescans them once, sees an album copied in, and stops with its context.
func TestKeepLibrary(t *testing.T) {
	t.Parallel()

	setup, _, tree := setupFixture(t)
	require.NoError(t, setup.KeepFolders(t.Context(), []string{tree}))

	sent := make(chan tea.Msg, 256)
	log := zerolog.Nop()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() {
		defer close(done)

		keepLibrary(ctx, setup.cfg, setup, func(msg tea.Msg) { sent <- msg }, &log)
	}()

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

	album := filepath.Join(tree, "Portishead", "Dummy")
	angel, err := os.ReadFile(filepath.Join(tree, "Massive Attack", "Mezzanine", "01 Angel.flac"))
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(album, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(album, "01 Mysterons.flac"), angel, 0o600))

	await("rescan of the new album", libraryScannedMsg{err: nil, changed: true})

	cancel()
	<-done
}
