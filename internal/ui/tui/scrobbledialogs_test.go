// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	confirmdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/confirm"
	lastfmdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/lastfm"
	listenbrainzdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	settingsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/settings"
)

// TestScrobbleChanged covers the command that tells the Settings view a service was linked or
// unlinked.
func TestScrobbleChanged(t *testing.T) {
	t.Parallel()

	assert.Equal(t, scrobbleChangedMsg{}, scrobbleChanged()())
}

// TestSettingsLinkDialogs covers Link… opening the service's link dialog once the secrets store
// is open, and nothing for a model with nothing to link with.
func TestSettingsLinkDialogs(t *testing.T) {
	t.Parallel()

	m, _ := settingsModel(t, nil)

	update(m, settingsview.ActionMsg{Arg: scrobble.ListenBrainz, Act: settingsview.ActionLink})
	assert.Nil(t, m.view.dialog, "nothing to link with")

	m.opts.Hooks.Scrobble = mocks.NewMockScrobbleLinker(t)

	update(m, settingsview.ActionMsg{Arg: scrobble.ListenBrainz, Act: settingsview.ActionLink})
	assert.IsType(t, &listenbrainzdialog.Dialog{}, m.view.dialog)

	update(m, settingsview.ActionMsg{Arg: scrobble.Lastfm, Act: settingsview.ActionLink})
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
	m, _ := settingsModel(t, func(opts *modelOptions) { opts.Hooks.Scrobble = linker })

	linked := []scrobble.Status{{Service: scrobble.ListenBrainz, User: designtest.BoardUser, Queued: 3, Linked: true}}
	linker.EXPECT().ScrobbleStatuses(mock.Anything).Return(linked, nil).Once()
	update(m, scrobbleChangedMsg{})

	status := m.view.settings.Link(scrobble.ListenBrainz)
	require.True(t, status.Linked)
	require.Equal(t, designtest.BoardUser, status.User)
	require.Equal(t, 3, status.Queued)

	update(m, settingsview.ActionMsg{Arg: scrobble.ListenBrainz, Act: settingsview.ActionUnlink})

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

	assert.False(t, m.view.settings.Link(scrobble.ListenBrainz).Linked, "the links are read again")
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

			linker := mocks.NewMockScrobbleLinker(t)
			linker.EXPECT().ScrobbleStatuses(mock.Anything).Return([]scrobble.Status{
				{Service: scrobble.Lastfm, User: "", Queued: tt.queued, Linked: true},
			}, nil).Once()

			m, _ := settingsModel(t, func(opts *modelOptions) { opts.Hooks.Scrobble = linker })
			update(m, scrobbleChangedMsg{})

			m.openScrobbleUnlink(scrobble.Lastfm)

			dialog, ok := m.view.dialog.(*confirmdialog.Dialog)
			require.True(t, ok)
			require.Len(t, dialog.Lines(), 1, "no account to name")
			assert.Equal(t, tt.want, dialog.Lines()[0].Text)
		})
	}
}

// TestScrobbleAsk covers the scrobbling spec taking the Settings view's asks to link and unlink a
// service, each through the secrets store, and leaving its other actions and other messages to
// the rest of the TUI.
func TestScrobbleAsk(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t, "dark")

	for _, msg := range []tea.Msg{
		settingsview.ActionMsg{Act: settingsview.ActionRescan, Arg: ""}, tea.KeyPressMsg{},
	} {
		_, ok := m.scrobbleAsk(msg)
		assert.False(t, ok, "%T", msg)
	}

	for _, act := range []settingsview.Action{settingsview.ActionLink, settingsview.ActionUnlink} {
		_, ok := m.scrobbleAsk(settingsview.ActionMsg{Act: act, Arg: scrobble.ListenBrainz})
		assert.True(t, ok, "action %d", act)
	}
}
