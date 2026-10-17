// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	"context"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// rig is a Welcome dialog wired to fakes that record what it counts, previews and keeps.
type rig struct {
	// countErr fails the counts when set.
	countErr error
	// dialog is the dialog.
	dialog *Dialog
	// found is what the counts find.
	found local.FileCount
	// counted records the folders each count asked for, in order.
	counted [][]string
	// kept records the folders each keep asked for, in order.
	kept [][]string
	// themes records each pick kept in the settings, as name/mode.
	themes []string
	// applied records each pick the dialog painted with, as name/mode.
	applied []string
	// dismissals counts the records of the first run dismissed.
	dismissals int
	// mu guards counted, which the counts write outside the update loop.
	mu sync.Mutex
}

// keptMsg is what the rig's keep of the folders delivers.
type keptMsg struct {
	// folders are the folders kept.
	folders []string
}

// themeKeptMsg is what the rig's keep of the theme delivers.
type themeKeptMsg struct {
	// pick is the pick kept.
	pick Pick
}

// dismissedMsg is what the rig's record of the dismissal delivers.
type dismissedMsg struct{}

// Board values.
const (
	// boardFiles is the number of audio files the first run board counts in ~/Music.
	boardFiles = 8412
	// gofiFamily is gofi's own theme family, which a pick that names no theme paints with.
	gofiFamily = "gofi"
	// modeAuto follows the terminal background.
	modeAuto = "auto"
	// modeDark uses the dark variant of a theme family.
	modeDark = "dark"
	// modeLight uses the light variant of a theme family.
	modeLight = "light"
)

// newRig returns the Welcome dialog over ~/Music with gofi's theme following a dark terminal,
// whose counts find boardFiles audio files, and which keeps the theme and the dismissal.
func newRig(t *testing.T) *rig {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	r := &rig{found: local.FileCount{Missing: nil, Files: boardFiles}}
	r.dialog = New(&Deps{
		Parent: t.Context(), Count: r.count,
		Apply:   func(name, mode string) { r.applied = append(r.applied, name+"/"+mode) },
		Resolve: func(pick Pick) (*theme.Theme, bool) { return resolve(themes, pick) },
		Family:  familyOf,
		Keep: func(folders []string) tea.Cmd {
			r.kept = append(r.kept, folders)

			return func() tea.Msg { return keptMsg{folders: folders} }
		},
		KeepTheme: func(pick Pick) tea.Cmd {
			r.themes = append(r.themes, pick.Name+"/"+pick.Mode)

			return func() tea.Msg { return themeKeptMsg{pick: pick} }
		},
		Dismiss: func() tea.Cmd {
			r.dismissals++

			return func() tea.Msg { return dismissedMsg{} }
		},
		Folder: "~/Music", Kept: Pick{Name: gofiFamily, Mode: modeAuto},
		Appearances: []Appearance{
			{Mode: modeAuto, Label: "Auto"}, {Mode: modeDark, Label: "Dark"}, {Mode: modeLight, Label: "Light"},
		},
	})

	return r
}

// count records the folders and answers with what the rig finds.
func (r *rig) count(_ context.Context, folders []string) (local.FileCount, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.counted = append(r.counted, folders)

	return r.found, r.countErr
}

// focusOn moves the focus to the first control of a kind.
func (r *rig) focusOn(t *testing.T, control Control) {
	t.Helper()

	for i, each := range r.dialog.controls() {
		if each == control {
			r.dialog.focus.At = i

			return
		}
	}

	require.Failf(t, "no such control", "%d", control)
}

// resolve finds the theme a pick paints with under a dark terminal, as the TUI does, falling
// back on gofi's family.
func resolve(themes []*theme.Theme, pick Pick) (*theme.Theme, bool) {
	appearance := theme.Dark
	if pick.Mode == modeLight {
		appearance = theme.Light
	}

	chosen, err := theme.Resolve(themes, pick.Name, appearance)
	if err == nil {
		return chosen, true
	}

	chosen, err = theme.Resolve(themes, gofiFamily, appearance)

	return chosen, err == nil
}

// familyOf returns the built-in family a theme is a variant of.
func familyOf(id string) (theme.Family, bool) {
	for _, family := range theme.Families() {
		if family.Dark == id || family.Light == id {
			return family, true
		}
	}

	return theme.Family{ID: "", Name: "", Dark: "", Light: ""}, false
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

// TestWelcomeControls covers the focus order, from the folder to Start, and add folder adding
// an empty folder below the last, which takes the focus and joins the order.
func TestWelcomeControls(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	d := r.dialog

	assert.Equal(t, []Control{
		Folder, AddFolder, Jellyfin, Navidrome, Plex, Radio, Theme, Auto, Dark, Light, Skip, Start,
	}, d.controls())
	assert.Equal(t, Folder, d.Focused())

	_, action := d.Key(keymap.Enter, "")
	assert.Equal(t, Stays, action)
	assert.Equal(t, AddFolder, d.Focused())

	d.Key(keymap.Enter, "")
	require.Len(t, d.folders, 2)
	assert.Equal(t, 1, d.focus.At, "the new folder takes the focus")
	assert.Equal(t, len(d.controls()), d.focus.Count)

	d.Key(keymap.PrevFocus, "")
	d.Key(keymap.PrevFocus, "")
	assert.Equal(t, Start, d.Focused(), "the focus goes round to Start")
}

// TestWelcomeStored covers a pick the settings hold after a change made elsewhere becoming the
// theme Skip puts back.
func TestWelcomeStored(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	r.dialog.Stored(Pick{Name: "nord", Mode: modeDark})

	_, action := r.dialog.Key(keymap.Esc, "")
	assert.Equal(t, Closes, action)
	assert.Equal(t, []string{"nord/dark"}, r.applied)
}
