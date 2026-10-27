// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	soundclouddialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/soundcloud"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// The fake stands in for the admin.
var _ soundcloudAdder = (*designtest.SoundCloud[source.Connection])(nil)

// soundcloudFormDialog returns the Add SoundCloud dialog of adder with the fake's app typed in
// and the focus on the client secret.
//
// Parameters:
//   - t: the test.
//   - adder: the adder.
//
// Returns:
//   - *soundclouddialog.Dialog[roster.Source]: the dialog.
func soundcloudFormDialog(t *testing.T, adder soundcloudAdder) *soundclouddialog.Dialog[source.Connection] {
	t.Helper()

	d := soundclouddialog.New(soundclouddialog.Deps[source.Connection]{Parent: t.Context(), Adder: adder, Renamer: adder, Run: testRun(t)})
	t.Cleanup(d.Release)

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
//   - *soundclouddialog.Dialog[roster.Source]: the dialog.
//   - tea.Cmd: the wait, which delivers a [soundclouddialog.AddedMsg].
func startedDialog(t *testing.T, adder soundcloudAdder) (*soundclouddialog.Dialog[source.Connection], tea.Cmd) {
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
