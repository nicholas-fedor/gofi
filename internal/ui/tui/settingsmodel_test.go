// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	confirmdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/confirm"
	lastfmdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/lastfm"
	listenbrainzdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// TestSettingsOpenSources covers Open Sources view: the Settings view closes and the Sources
// view opens in its place.
func TestSettingsOpenSources(t *testing.T) {
	t.Parallel()

	m, _ := settingsModel(t, nil)

	update(m, settingsActionMsg{arg: "", act: actionOpenSources})
	assert.Nil(t, m.view.settings)
	assert.Equal(t, tabSources, m.view.tab)
}

// TestSettingsWelcomeAgain covers Show the welcome again: ui.first_run is on again and the
// Welcome dialog shows in place of the Settings view.
func TestSettingsWelcomeAgain(t *testing.T) {
	t.Parallel()

	m, cfg := settingsModel(t, func(opts *Options) { opts.Setup = newFakeSetup() })

	_, err := cfg.Set(t.Context(), firstRunSetting, []string{textFalse})
	require.NoError(t, err)

	update(m, settingsActionMsg{arg: "", act: actionWelcome})
	assert.Nil(t, m.view.settings)
	require.NotNil(t, m.view.welcome)

	on, err := cfg.Bool(t.Context(), firstRunSetting)
	require.NoError(t, err)
	assert.True(t, on)
	assert.Equal(t, []string{welcomeCrumb}, crumbsOf(&m.view))
}

// TestSettingsRemoveFolder covers Remove on a music folder: the confirm dialog names the folder
// and that its tracks leave the library, n keeps it, and y removes it from the settings. The
// last folder's dialog says its tracks stay.
func TestSettingsRemoveFolder(t *testing.T) {
	t.Parallel()

	m, cfg := settingsModel(t, nil)
	music := filepath.Join(xdg.Home, "Music")

	_, err := cfg.Set(t.Context(), libraryPathsKey, []string{music, boardNASFolder})
	require.NoError(t, err)
	update(m, settingsChangedMsg{pick: themePick{name: m.opts.Theme, mode: m.opts.Appearance}})
	require.Equal(t, []string{music, boardNASFolder}, m.view.settings.values.folders())

	update(m, settingsActionMsg{arg: boardNASFolder, act: actionRemoveFolder})

	dialog, ok := m.view.dialog.(*confirmdialog.Dialog)
	require.True(t, ok)
	assert.Equal(t, "Remove "+boardNASFolder, dialog.Title())
	assert.Equal(t, droppedTracksCopy, dialog.Lines()[1].Text)

	update(m, keyRune('n'))
	assert.Nil(t, m.view.dialog)

	update(m, settingsActionMsg{arg: boardNASFolder, act: actionRemoveFolder})
	update(m, keyRune('y'))
	assert.Nil(t, m.view.dialog)

	folders, err := cfg.Paths(t.Context(), libraryPathsKey)
	require.NoError(t, err)
	assert.Equal(t, []string{music}, folders)

	update(m, settingsActionMsg{arg: music, act: actionRemoveFolder})

	dialog, ok = m.view.dialog.(*confirmdialog.Dialog)
	require.True(t, ok)
	assert.Equal(t, keptTracksCopy, dialog.Lines()[1].Text, "the last folder's tracks stay")
}

// TestSettingsRescan covers Rescan now going through the running gofi's scanner, a model
// without one scanning nothing, and a failed scan being logged.
func TestSettingsRescan(t *testing.T) {
	t.Parallel()

	m, _ := settingsModel(t, nil)
	assert.Nil(t, m.rescanLibrary(), "nothing to scan with")

	var logs bytes.Buffer

	scanner := mocks.NewMockLibraryScanner(t)
	scanner.EXPECT().ScanLibrary(mock.Anything, mock.Anything).Return(local.Result{}, errScanning).Once()

	m.opts.Hooks.Scanner, m.log = scanner, zerolog.New(&logs)

	update(m, settingsActionMsg{arg: "", act: actionRescan})
	assert.Contains(t, logs.String(), errScanning.Error())

	logs.Reset()
	update(m, libraryRescannedMsg{err: context.Canceled})
	assert.Empty(t, logs.String(), "a canceled scan is not logged")
}

// TestSettingsLinkDialogs covers Link… opening the service's link dialog once the secrets store
// is open, and nothing for a model with nothing to link with.
func TestSettingsLinkDialogs(t *testing.T) {
	t.Parallel()

	m, _ := settingsModel(t, nil)

	update(m, settingsActionMsg{arg: scrobble.ListenBrainz, act: actionLink})
	assert.Nil(t, m.view.dialog, "nothing to link with")

	m.opts.Hooks.Scrobble = mocks.NewMockScrobbleLinker(t)

	update(m, settingsActionMsg{arg: scrobble.ListenBrainz, act: actionLink})
	assert.IsType(t, &listenbrainzdialog.Dialog{}, m.view.dialog)

	update(m, settingsActionMsg{arg: scrobble.Lastfm, act: actionLink})
	assert.IsType(t, &lastfmdialog.Dialog{}, m.view.dialog)

	m.closeDialog()
	m.openScrobbleLink("spotify")
	assert.Nil(t, m.view.dialog, "no other service links")
}

// TestSettingsUnlink covers Unlink: the confirm dialog names the account and the queued plays
// it drops, and y unlinks the service and reads the links again.
func TestSettingsUnlink(t *testing.T) {
	t.Parallel()

	linker := mocks.NewMockScrobbleLinker(t)
	m, _ := settingsModel(t, func(opts *Options) { opts.Hooks.Scrobble = linker })

	linked := []scrobble.Status{{Service: scrobble.ListenBrainz, User: designtest.BoardUser, Queued: 3, Linked: true}}
	linker.EXPECT().ScrobbleStatuses(mock.Anything).Return(linked, nil).Once()
	update(m, scrobbleChangedMsg{})
	require.Equal(t, linked, m.view.settings.links)

	update(m, settingsActionMsg{arg: scrobble.ListenBrainz, act: actionUnlink})

	dialog, ok := m.view.dialog.(*confirmdialog.Dialog)
	require.True(t, ok)
	assert.Equal(t, "Unlink ListenBrainz", dialog.Title())
	assert.Equal(t, []confirmdialog.Line{
		{Text: "linked as nick", Tone: dialog.Lines()[0].Tone}, {Text: "Drops 3 queued plays", Tone: dialog.Lines()[1].Tone},
	}, dialog.Lines())

	unlinked := []scrobble.Status{{Service: scrobble.ListenBrainz, User: "", Queued: 0, Linked: false}}

	linker.EXPECT().UnlinkScrobble(mock.Anything, scrobble.ListenBrainz).Return(nil).Once()
	linker.EXPECT().ScrobbleStatuses(mock.Anything).Return(unlinked, nil).Once()

	update(m, keyRune('y'))
	assert.Nil(t, m.view.dialog)
	assert.Equal(t, unlinked, m.view.settings.links)
}

// TestUnlinkDrops covers the line of the unlink dialog that counts the plays it drops.
func TestUnlinkDrops(t *testing.T) {
	t.Parallel()

	// tests lists queued plays and the line that counts them.
	tests := []struct {
		queued int
		want   string
	}{
		{0, nothingQueuedCopy}, {1, "Drops 1 queued play"}, {1500, "Drops 1,500 queued plays"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()

			m, _ := settingsModel(t, func(opts *Options) { opts.Hooks.Scrobble = mocks.NewMockScrobbleLinker(t) })
			m.view.settings.links = []scrobble.Status{{Service: scrobble.Lastfm, User: "", Queued: tt.queued, Linked: true}}

			m.openScrobbleUnlink(scrobble.Lastfm)

			dialog, ok := m.view.dialog.(*confirmdialog.Dialog)
			require.True(t, ok)
			require.Len(t, dialog.Lines(), 1, "no account to name")
			assert.Equal(t, tt.want, dialog.Lines()[0].Text)
		})
	}
}

// TestSettingsMsgsWithoutTheView covers the Settings view's messages once it closed: they are
// taken and dropped, and a failed change is still logged.
func TestSettingsMsgsWithoutTheView(t *testing.T) {
	t.Parallel()

	m, _ := settingsModel(t, nil)
	m.closeSettings()

	var logs bytes.Buffer

	m.log = zerolog.New(&logs)

	for _, msg := range []any{
		settingsReadMsg{err: nil, values: nil},
		settingWrittenMsg{err: errFake, key: clipKey},
		scrobbleLinksMsg{err: nil, statuses: nil},
		scrobbleChangedMsg{},
		desktopCheckedMsg{},
	} {
		cmd, ok := m.settingsMsg(msg)
		assert.True(t, ok, "%T", msg)
		assert.Nil(t, cmd, "%T", msg)
	}

	assert.Contains(t, logs.String(), errFake.Error())

	_, ok := m.settingsMsg(stationsChangedMsg{})
	assert.False(t, ok)

	m.openFolderDialog()
	m.openRemoveFolder("/a")
	m.openScrobbleUnlink(scrobble.Lastfm)
	assert.Nil(t, m.view.dialog, "no dialog opens without the view")
}
