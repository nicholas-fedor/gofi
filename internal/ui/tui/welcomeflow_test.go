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
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	jellyfindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/jellyfin"
	plexdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/plex"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	stationdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/station"
	subsonicdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/subsonic"
)

// TestWelcomeShows covers the first run showing in place of the open tab: the breadcrumb names
// it, the sidebar lists no source, and Init counts its folder's audio files.
func TestWelcomeShows(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, true)
	require.NotNil(t, rig.model.view.welcome)

	drain(t, rig.model, rig.model.Init())
	assert.Equal(t, folderCount{files: boardFiles, state: countDone}, rig.model.view.welcome.count)

	frame := plainFrame(rig.model)
	assert.Contains(t, frame, welcomeCrumb)
	assert.Contains(t, frame, noSourcesCopy)
	assert.Contains(t, frame, "8,412 audio files found")
	assert.Equal(t, []string{welcomeCrumb}, crumbsOf(&rig.model.view))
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

	focusWelcome(t, w, welcomeNavidrome)
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})
	require.IsType(t, &subsonicdialog.Dialog{}, rig.model.view.dialog)

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Nil(t, rig.model.view.dialog)
	require.NotNil(t, rig.model.view.welcome, "esc closed the dialog over the first run")

	rig.send(t, signin.ServerAddedMsg{Err: nil, Conn: rig.adder.Conn, Albums: menuServerCount, Gen: 0})
	assert.NotContains(t, plainFrame(rig.model), noSourcesCopy)
	assert.Contains(t, plainFrame(rig.model), "Navidrome   2,104")

	focusWelcome(t, w, welcomeRadio)
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})
	require.IsType(t, &stationdialog.Dialog{}, rig.model.view.dialog)

	rig.send(t, tea.PasteMsg{Content: "FIP"})
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})
	rig.send(t, tea.PasteMsg{Content: "https://icecast.radiofrance.fr/fip-hifi.aac"})
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})

	assert.Nil(t, rig.model.view.dialog)
	assert.Equal(t, []string{"FIP=https://icecast.radiofrance.fr/fip-hifi.aac"}, rig.setup.stations)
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

	focusWelcome(t, w, welcomeJellyfin)
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})
	require.IsType(t, &jellyfindialog.Dialog{}, rig.model.view.dialog)

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEscape})
	focusWelcome(t, w, welcomePlex)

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

	focusWelcome(t, rig.model.view.welcome, welcomeStart)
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

	_, err = cfg.Set(ctx, libraryPathsKey, []string{t.TempDir()})
	require.NoError(t, err)

	due, err = welcomeDue(ctx, cfg, alone)
	require.NoError(t, err)
	assert.False(t, due, "a music folder is there")

	require.NoError(t, cfg.Reset(ctx, libraryPathsKey))
	_, err = cfg.Set(ctx, firstRunSetting, []string{"false"})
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

// focusWelcome moves the Welcome dialog's focus to the first control of a kind.
func focusWelcome(t *testing.T, w *welcomeState, control welcomeControl) {
	t.Helper()

	for i, each := range w.controls() {
		if each == control {
			w.focus.At = i

			return
		}
	}

	require.Failf(t, "no such control", "%d", control)
}
