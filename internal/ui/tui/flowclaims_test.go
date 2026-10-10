// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
)

// TestClaim covers a dialog taking each kind of outcome of its own current call, dropping its
// own outcome of an earlier call, and leaving another dialog's outcome and a message that is no
// outcome alone.
func TestClaim(t *testing.T) {
	t.Parallel()

	plexDlg, jellyfinDlg := &plexDialog{gen: 2}, &jellyfinDialog{gen: 2}
	subsonicDlg, stationDlg := &subsonicDialog{gen: 2}, &stationDialog{gen: 2}
	themeDlg := &themeImportDialog{gen: 2}

	// tests lists each message, the dialog it is offered to, and how the dialog takes it.
	tests := []struct {
		// msg is the message.
		msg tea.Msg
		// dialog is the dialog offered it.
		dialog any
		// name names the case.
		name string
		// current reports whether the message is the dialog's current outcome.
		current bool
		// mine reports whether the message is one of the dialog's outcomes.
		mine bool
	}{
		{name: "added", msg: serverAddedMsg{owner: plexDlg, gen: 2}, dialog: plexDlg, current: true, mine: true},
		{name: "station", msg: stationAddedMsg{owner: stationDlg, gen: 2}, dialog: stationDlg, current: true, mine: true},
		{name: "tested", msg: subsonicTestedMsg{owner: subsonicDlg, gen: 2}, dialog: subsonicDlg, current: true, mine: true},
		{name: "started", msg: jellyfinStartedMsg{owner: jellyfinDlg, gen: 2}, dialog: jellyfinDlg, current: true, mine: true},
		{name: "code", msg: plexStartedMsg{owner: plexDlg, gen: 2}, dialog: plexDlg, current: true, mine: true},
		{name: "approved", msg: plexApprovedMsg{owner: plexDlg, gen: 2}, dialog: plexDlg, current: true, mine: true},
		{name: "tick", msg: plexTickMsg{owner: plexDlg, gen: 2}, dialog: plexDlg, current: true, mine: true},
		{name: "theme pause", msg: themeTickMsg{owner: themeDlg, gen: 2}, dialog: themeDlg, current: true, mine: true},
		{name: "theme read", msg: themeReadMsg{owner: themeDlg, gen: 2}, dialog: themeDlg, current: true, mine: true},
		{name: "theme kept", msg: themeKeptMsg{owner: themeDlg, gen: 2}, dialog: themeDlg, current: true, mine: true},
		{name: "earlier call", msg: plexTickMsg{owner: plexDlg, gen: 1}, dialog: plexDlg, current: false, mine: true},
		{name: "other dialog", msg: serverAddedMsg{owner: jellyfinDlg, gen: 2}, dialog: plexDlg, current: false, mine: false},
		{name: "no outcome", msg: tea.KeyPressMsg{}, dialog: plexDlg, current: false, mine: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			current, mine := claim(tt.dialog, 2, tt.msg)
			assert.Equal(t, tt.current, current)
			assert.Equal(t, tt.mine, mine)
		})
	}
}
