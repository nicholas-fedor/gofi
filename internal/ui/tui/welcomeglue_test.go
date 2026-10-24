// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	jellyfindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/jellyfin"
	plexdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/plex"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	stationdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/station"
	subsonicdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/subsonic"
	welcomedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/welcome"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// TestWelcomeShows covers the first run showing in place of the open tab: the breadcrumb names
// it, the sidebar lists no source, and Init counts its folder's audio files.
func TestWelcomeShows(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, true)
	require.NotNil(t, rig.model.view.welcome)

	drain(t, rig.model, rig.model.Init())

	frame := plainFrame(rig.model)
	assert.Contains(t, frame, welcomedialog.Crumb)
	assert.Contains(t, frame, noSourcesCopy)
	assert.Contains(t, frame, "8,412 audio files found")
	assert.Equal(t, []string{welcomedialog.Crumb}, crumbsOf(&rig.model.view))
}

// TestWelcomeHidden covers the first run not showing when the options do not ask for it, or
// when the model has nothing to keep what it picks with, and Init then counting nothing.
func TestWelcomeHidden(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	assert.Nil(t, rig.model.view.welcome)
	assert.Nil(t, rig.model.countWelcome())

	rig.model.opts.Welcome, rig.model.opts.Setup = true, nil
	rig.model.openWelcome(t.Context())
	assert.Nil(t, rig.model.view.welcome)
}

// TestWelcomeOpensDialogs covers the Navidrome button opening the Add Navidrome / Subsonic
// dialog over the first run, a server added through it showing in the sidebar in place of none
// yet, and the Radio button's Add station dialog adding a station, which loads the stations.
func TestWelcomeOpensDialogs(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, true)
	w := rig.model.view.welcome

	focusWelcome(t, w, welcomedialog.Navidrome)
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})
	require.IsType(t, &subsonicdialog.Dialog{}, rig.model.view.dialog)

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Nil(t, rig.model.view.dialog)
	require.NotNil(t, rig.model.view.welcome, "esc closed the dialog over the first run")

	rig.send(t, signin.ServerAddedMsg{Err: nil, Conn: rig.adder.Conn, Albums: menuServerCount, Gen: 0})
	assert.NotContains(t, plainFrame(rig.model), noSourcesCopy)
	assert.Contains(t, plainFrame(rig.model), "Navidrome   2,104")

	focusWelcome(t, w, welcomedialog.Radio)
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})
	require.IsType(t, &stationdialog.Dialog{}, rig.model.view.dialog)

	rig.send(t, tea.PasteMsg{Content: "FIP"})
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})
	rig.send(t, tea.PasteMsg{Content: "https://icecast.radiofrance.fr/fip-hifi.aac"})
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})

	assert.Nil(t, rig.model.view.dialog)
	assert.Equal(t, []string{"FIP=https://icecast.radiofrance.fr/fip-hifi.aac"}, rig.stations.Added)
	assert.True(t, rig.model.view.radio.Loaded(), "the stations were listed again")

	rig.send(t, stationdialog.AddedMsg{Err: errFake, Owner: nil, Gen: 0})
	assert.Contains(t, rig.log.String(), "could not add the station")
}

// TestWelcomeOpensSignIns covers the Jellyfin button opening the Add Jellyfin dialog over the
// first run, and the Plex button the Link Plex dialog, which asks plex.tv for a code as it
// opens.
func TestWelcomeOpensSignIns(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, true)
	plexLinker := designtest.NewPlex(t)
	rig.model.opts.Jellyfin, rig.model.opts.Plex = designtest.NewJellyfin(t), plexLinker
	w := rig.model.view.welcome

	focusWelcome(t, w, welcomedialog.Jellyfin)
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})
	require.IsType(t, &jellyfindialog.Dialog{}, rig.model.view.dialog)

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEscape})
	focusWelcome(t, w, welcomedialog.Plex)

	_, cmd := rig.model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.IsType(t, &plexdialog.Dialog{}, rig.model.view.dialog)
	require.NotNil(t, cmd)
	assert.NotNil(t, rig.model.view.welcome, "the dialog shows over the first run")
}

// TestWelcomeStartScans covers Start closing the first run, keeping its folder and scanning it,
// and the local files, which are active, listing again with what the scan found. A failed scan
// is logged.
func TestWelcomeStartScans(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, true)
	browser := listingBrowser(sources.LocalKey, 3, 3)
	rig.model.lineup.list[0].Browser = browser

	focusWelcome(t, rig.model.view.welcome, welcomedialog.Start)
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})

	assert.Nil(t, rig.model.view.welcome)
	assert.Equal(t, [][]string{{"~/Music"}}, rig.setup.kept)
	assert.Equal(t, 1, rig.setup.scans)
	assert.NotEmpty(t, browser.queries, "the local files were listed again")
	assert.Contains(t, plainFrame(rig.model), "● Local")

	rig.send(t, libraryScannedMsg{err: errFake, changed: false})
	assert.Contains(t, rig.log.String(), "could not scan the music folders")

	assert.Nil(t, rig.model.landScan(&libraryScannedMsg{err: nil, changed: false}), "a scan that changed nothing")

	rig.model.lineup.choose(sources.LocalKey)
	rig.model.lineup.add(Source{Key: "zed:9", Name: "Zed"})
	rig.model.lineup.choose("zed:9")

	before := len(browser.queries)

	for _, msg := range runBatch(t, rig.model.landScan(&libraryScannedMsg{err: nil, changed: true})) {
		rig.model.Update(msg)
	}

	assert.Len(t, browser.queries, before+1, "a server that is active lists nothing, and the files are counted")

	total, ok := rig.model.lineup.total(sources.LocalKey)
	require.True(t, ok)
	assert.Equal(t, 3, total, "the sidebar counts the local files")
}

// TestWelcomeSkipKey covers esc on the first run closing it, which leaves the sidebar listing
// the local files.
func TestWelcomeSkipKey(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, true)
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEscape})

	assert.Nil(t, rig.model.view.welcome)
	assert.Empty(t, rig.setup.kept)
	assert.Contains(t, plainFrame(rig.model), "● Local")
}

// TestWelcomeDue covers when the first run shows at startup: with ui.first_run on, no music
// folders and no servers, and not once a server, a folder, or the dismissal is there, nor when
// the settings cannot be read.
func TestWelcomeDue(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	cfg := settings.New(db, settings.Builtin())
	alone := []Source{{Key: sources.LocalKey}}

	due, err := welcomeDue(ctx, cfg, alone)
	require.NoError(t, err)
	assert.True(t, due)

	due, err = welcomeDue(ctx, cfg, []Source{{Key: sources.LocalKey}, {Key: "navidrome:1"}})
	require.NoError(t, err)
	assert.False(t, due, "a server is there")

	_, err = cfg.Set(ctx, settings.LibraryPathsKey, []string{t.TempDir()})
	require.NoError(t, err)

	due, err = welcomeDue(ctx, cfg, alone)
	require.NoError(t, err)
	assert.False(t, due, "a music folder is there")

	require.NoError(t, cfg.Reset(ctx, settings.LibraryPathsKey))
	_, err = cfg.Set(ctx, settings.FirstRunKey, []string{"false"})
	require.NoError(t, err)

	due, err = welcomeDue(ctx, cfg, alone)
	require.NoError(t, err)
	assert.False(t, due, "the first run was dismissed")

	require.NoError(t, db.Close())

	_, err = welcomeDue(ctx, cfg, alone)
	require.Error(t, err)
}

// TestWelcomeDismissedLogged covers a dismissal that could not be kept being logged.
func TestWelcomeDismissedLogged(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, true)

	rig.send(t, welcomeDismissedMsg{err: nil})
	assert.Empty(t, rig.log.String())

	rig.send(t, welcomeDismissedMsg{err: errFake})
	assert.Contains(t, rig.log.String(), "could not keep the first run dismissed")
}

// focusWelcome moves the Welcome dialog's focus to the first control of a kind, a step at a time
// as tab does.
func focusWelcome(t *testing.T, w *welcomedialog.Dialog, control welcomedialog.Control) {
	t.Helper()

	for range w.ZoneOf(welcomedialog.Start).Index + 1 {
		if w.Focused() == control {
			return
		}

		w.Key(keymap.NextFocus, "")
	}

	require.Failf(t, "no such control", "%d", control)
}

// TestWelcomeKeeps covers what the first run keeps through the model: the dismissal in
// ui.first_run, a failed write of it wrapped with the setting's name, the picked theme, and the
// folders, which are then scanned, or not when they cannot be kept.
func TestWelcomeKeeps(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, true)
	db, cfg := settingsDB(t)
	rig.model.opts.Settings = cfg

	assert.Equal(t, welcomeDismissedMsg{err: nil}, rig.model.dismissWelcome()())

	on, err := cfg.Bool(t.Context(), settings.FirstRunKey)
	require.NoError(t, err)
	assert.False(t, on)

	assert.Equal(t, settingsSavedMsg{err: nil},
		rig.model.keepWelcomeTheme(theme.Pick{Name: theme.FallbackFamily, Mode: theme.ModeLight})())
	appearance, err := cfg.Get(t.Context(), settings.AppearanceKey)
	require.NoError(t, err)
	assert.Equal(t, theme.ModeLight, appearance.Text)

	scanned := rig.model.keepFolders([]string{"~/Music", "/mnt/nas/music"})()
	assert.Equal(t, libraryScannedMsg{err: nil, changed: true}, scanned)
	assert.Equal(t, [][]string{{"~/Music", "/mnt/nas/music"}}, rig.setup.kept)
	assert.Equal(t, 1, rig.setup.scans)

	rig.setup.keepErr = errFake
	assert.Equal(t, libraryScannedMsg{err: errFake, changed: false}, rig.model.keepFolders([]string{"~/Music"})())
	assert.Equal(t, 1, rig.setup.scans, "folders that cannot be kept are not scanned")

	require.NoError(t, db.Close())

	dismissed, ok := rig.model.dismissWelcome()().(welcomeDismissedMsg)
	require.True(t, ok)
	require.ErrorContains(t, dismissed.err, "set ui.first_run: ")
}

// runBatch runs a command and the commands of the batches it returns, and returns what they
// deliver.
func runBatch(t *testing.T, cmd tea.Cmd) []tea.Msg {
	t.Helper()

	var msgs []tea.Msg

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
			msgs = append(msgs, msg)
		}
	}

	return msgs
}
