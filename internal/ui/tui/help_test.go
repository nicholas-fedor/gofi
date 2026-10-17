// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
)

// TestHelpKey covers the help overlay's keys: the help key opens it and leaves every other key
// to the rest of the TUI while it is closed, and while it is open the help key and esc close it,
// ctrl+c passes on to quit, and every other key, q included, is taken and does nothing.
func TestHelpKey(t *testing.T) {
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
		{name: "help opens", msg: keyRune('?'), open: false, wantOpen: true, wantTaken: true},
		{name: "closed passes keys on", msg: keyRune('a'), open: false, wantOpen: false, wantTaken: false},
		{name: "closed passes esc on", msg: keyCode(tea.KeyEscape), open: false, wantOpen: false, wantTaken: false},
		{name: "help closes", msg: keyRune('?'), open: true, wantOpen: false, wantTaken: true},
		{name: "esc closes", msg: keyCode(tea.KeyEscape), open: true, wantOpen: false, wantTaken: true},
		{name: "q does nothing", msg: keyRune('q'), open: true, wantOpen: true, wantTaken: true},
		{
			name: "ctrl+c passes on", msg: tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}, open: true, wantOpen: true,
			wantTaken: false,
		},
		{name: "movement does nothing", msg: keyCode(tea.KeyDown), open: true, wantOpen: true, wantTaken: true},
		{name: "space does nothing", msg: keyCode(tea.KeySpace), open: true, wantOpen: true, wantTaken: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			help := helpState{open: tt.open}

			assert.Equal(t, tt.wantTaken, help.key(tt.msg.String()))
			assert.Equal(t, tt.wantOpen, help.open)
		})
	}
}

// TestHelpGroups covers the table of key descriptions: every group and entry says something,
// no key press is described twice, and the entries built from the key handling's own values read
// as the board shows them.
func TestHelpGroups(t *testing.T) {
	t.Parallel()

	groups := helpGroups()
	described := map[string]string{}

	assert.Len(t, groups, 3)

	for _, group := range groups {
		assert.NotEmpty(t, group.title)
		assert.NotEmpty(t, group.entries, group.title)

		for _, entry := range group.entries {
			assert.NotEmpty(t, entry.caps, group.title)
			assert.NotEmpty(t, entry.text, entry.caps)
			assert.NotEmpty(t, entry.keys, entry.caps)

			for _, key := range entry.keys {
				assert.NotContains(t, described, key, "%q is described by %q and %q", key, described[key], entry.caps)
				described[key] = entry.caps
			}
		}
	}

	assert.Equal(t, "1–7", described["1"], "the tab keys")
	assert.Equal(t, described["1"], described[tabSources.key()], "the tab keys")
	assert.Equal(t, "seek ±5 s", groups[1].entries[2].text, "the seek step")
}

// TestViewHelp covers the group named after the open view: SOURCES on the Sources view with its
// keys, which ? lists in a fourth column, and none on a view without keys the help names or while
// the Settings, Now playing or Search view covers the Sources view.
func TestViewHelp(t *testing.T) {
	t.Parallel()

	vw := view{tab: tabSources}
	groups := viewHelp(&vw)
	require.Len(t, groups, 1)
	assert.Equal(t, "SOURCES", groups[0].title)

	keys := make([]string, 0, len(groups[0].entries))
	for _, entry := range groups[0].entries {
		keys = append(keys, entry.caps+" "+entry.text)
	}

	assert.Equal(t, sourcesKeys(), keys, "the help names the keys the key line names")

	vw.searching = true
	assert.Empty(t, viewHelp(&vw))

	vw.searching, vw.tab = false, tabAlbums
	assert.Empty(t, viewHelp(&vw))

	geometry := layoutHelp(&layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, append(helpGroups(), groups...))
	assert.Len(t, geometry.columns, 4, "four groups take four columns")
}
