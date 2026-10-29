// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// soundcloudDialog returns the Add SoundCloud dialog over adder, released as the test ends.
//
// Parameters:
//   - t: the test.
//   - adder: the adder.
//
// Returns:
//   - *accountdialog.Dialog: the dialog.
func soundcloudDialog(t *testing.T, adder *designtest.SoundCloud) *accountdialog.Dialog {
	t.Helper()

	accts := designtest.NewAccounts(t)
	accts.SoundCloud = adder

	d := accountdialog.New(accountdialog.Deps{Parent: t.Context(), Accounts: accts, Run: testRun(t)},
		accountdialog.SoundCloud())
	t.Cleanup(d.Release)

	return d
}

// soundcloudFormDialog returns the Add SoundCloud dialog of adder with the fake's app typed in
// and the focus on the client secret.
//
// Parameters:
//   - t: the test.
//   - adder: the adder.
//
// Returns:
//   - *accountdialog.Dialog: the dialog.
func soundcloudFormDialog(t *testing.T, adder *designtest.SoundCloud) *accountdialog.Dialog {
	t.Helper()

	d := soundcloudDialog(t, adder)

	d.Paste(soundcloudtest.ClientID)
	d.Key("tab", "")
	d.Paste(soundcloudtest.ClientSecret)

	return d
}

// startedDialog returns the Add SoundCloud dialog of adder with its sign-in started and waiting,
// and the wait's command, which the test runs when it chooses.
//
// Parameters:
//   - t: the test.
//   - adder: the adder.
//
// Returns:
//   - *accountdialog.Dialog: the dialog.
//   - tea.Cmd: the wait, which delivers a [signin.ServerAddedMsg].
func startedDialog(t *testing.T, adder *designtest.SoundCloud) (*accountdialog.Dialog, tea.Cmd) {
	t.Helper()

	d := soundcloudFormDialog(t, adder)

	start, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, start)

	wait, closed, ok := d.Land(start())
	require.True(t, ok)
	require.False(t, closed)
	require.NotNil(t, wait)
	require.Contains(t, drawnDialog(t, d), "and allow gofi.", "the dialog waits for the user to allow gofi")

	return d, wait
}
