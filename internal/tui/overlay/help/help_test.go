// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package help

import (
	"os"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestMain points the home and XDG directories at a temporary directory, since the tests that
// run the whole TUI open a session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// boardGroups returns the global table with the keys the model binds, as the help overlay
// board lists them.
//
// Returns:
//   - []keymap.Group: the groups.
func boardGroups() []keymap.Group {
	return Groups(&Bindings{
		Views: []string{"1", "2", "3", "4", "5", "6", "7"}, Grid: "v", Seek: 5 * time.Second,
		Jump: 30 * time.Second,
	})
}

// TestKey covers the help overlay's keys. While it is closed, the help key opens it and every
// other key goes to the rest of the TUI. While it is open:
//   - the help key and esc close it.
//   - ctrl+c passes on to quit.
//   - every other key, q included, is taken and does nothing.
func TestKey(t *testing.T) {
	t.Parallel()

	// tests lists each key press with the overlay's state before and after it.
	tests := []struct {
		// name names the case.
		name string
		// msg is the key press.
		msg tea.KeyPressMsg
		// open is whether the overlay shows before the key press.
		open bool
		// wantOpen is whether it shows after.
		wantOpen bool
		// wantTaken is whether the overlay takes the key press.
		wantTaken bool
	}{
		{name: "help opens", msg: tea.KeyPressMsg{Code: '?', Text: "?"}, open: false, wantOpen: true, wantTaken: true},
		{name: "closed passes keys on", msg: tea.KeyPressMsg{Code: 'a', Text: "a"}, open: false, wantOpen: false, wantTaken: false},
		{name: "closed passes esc on", msg: tea.KeyPressMsg{Code: tea.KeyEscape}, open: false, wantOpen: false, wantTaken: false},
		{name: "help closes", msg: tea.KeyPressMsg{Code: '?', Text: "?"}, open: true, wantOpen: false, wantTaken: true},
		{name: "esc closes", msg: tea.KeyPressMsg{Code: tea.KeyEscape}, open: true, wantOpen: false, wantTaken: true},
		{name: "q does nothing", msg: tea.KeyPressMsg{Code: 'q', Text: "q"}, open: true, wantOpen: true, wantTaken: true},
		{
			name: "ctrl+c passes on", msg: tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}, open: true, wantOpen: true,
			wantTaken: false,
		},
		{name: "movement does nothing", msg: tea.KeyPressMsg{Code: tea.KeyDown}, open: true, wantOpen: true, wantTaken: true},
		{name: "space does nothing", msg: tea.KeyPressMsg{Code: tea.KeySpace}, open: true, wantOpen: true, wantTaken: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			overlay := State{Open: tt.open}

			assert.Equal(t, tt.wantTaken, overlay.Key(tt.msg.String()))
			assert.Equal(t, tt.wantOpen, overlay.Open)
		})
	}
}

// TestGroups covers the table of key descriptions:
//   - every group and entry says something.
//   - no key press is described twice.
//   - the entries built from the bindings read as the board shows them.
func TestGroups(t *testing.T) {
	t.Parallel()

	groups := boardGroups()
	described := map[string]string{}

	assert.Len(t, groups, 3)

	for _, group := range groups {
		assert.NotEmpty(t, group.Title)
		assert.NotEmpty(t, group.Entries, group.Title)

		for _, entry := range group.Entries {
			assert.NotEmpty(t, entry.Caps, group.Title)
			assert.NotEmpty(t, entry.Text, entry.Caps)
			assert.NotEmpty(t, entry.Keys, entry.Caps)

			for _, key := range entry.Keys {
				assert.NotContains(t, described, key, "%q is described by %q and %q", key, described[key], entry.Caps)
				described[key] = entry.Caps
			}
		}
	}

	assert.Equal(t, "1–7", described["7"], "the view keys")
	assert.Equal(t, "list / grid", groups[2].Entries[5].Text, "the grid key")
	assert.Equal(t, "v", described["v"], "the grid key")
	assert.Equal(t, "seek ±5 s", groups[1].Entries[2].Text, "the seek step")
	assert.Equal(t, "seek ±30 s", groups[1].Entries[3].Text, "the seek jump")
}
