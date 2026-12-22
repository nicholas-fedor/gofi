// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// rig is a Welcome dialog wired to fakes that record what it counts, previews, and keeps. The rig
// is the dialog's setup of the folders and its settings.
type rig struct {
	// countErr fails the counts when set.
	countErr error
	// keepErr fails the keep of the folders when set.
	keepErr error
	// setErr fails the record of the dismissal when set.
	setErr error
	// dialog is the dialog under test.
	dialog *firstRun
	// found is what the counts find.
	found source.FileCount
	// held is the pick stored in the settings.
	held theme.Pick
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
	// scans counts the scans of the music folders.
	scans int
	// mu guards counted, which the counts write outside the update loop.
	mu sync.Mutex
}

// themeKeptMsg is what the rig's keep of the theme delivers.
type themeKeptMsg struct {
	// pick is the pick kept.
	pick theme.Pick
}

// The rig counts, keeps, and scans the folders and records the dismissal.
var (
	_ Setup  = (*rig)(nil)
	_ setter = (*rig)(nil)
)

// errFake is the failure the rig's calls return when a test sets them to fail.
var errFake = errors.New("fake failure")

// Board values.
const (
	// boardFiles is the number of audio files the first run board counts in ~/Music.
	boardFiles = 8412
)

// newRig returns the Welcome dialog over ~/Music, with gofi's theme following a dark terminal. Its
// counts find 8,412 audio files, it keeps the theme and the dismissal, and its calls run at once.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig: the rig.
func newRig(t *testing.T) *rig {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	r := &rig{
		found: source.FileCount{Missing: nil, Files: boardFiles},
		held:  theme.Pick{Name: theme.FallbackFamily, Mode: theme.ModeAuto},
	}
	rt := &dialog.Runtime{Ctx: t.Context(), Run: func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
		return func() tea.Msg { return fn(t.Context()) }
	}}
	r.dialog = newFirstRun(rt, &Deps{
		Setup: r, Settings: r,
		Apply:   func(name, mode string) { r.applied = append(r.applied, name+"/"+mode) },
		Resolve: func(pick theme.Pick) (*theme.Theme, bool) { return resolve(themes, pick) },
		KeepTheme: func(pick theme.Pick) tea.Cmd {
			r.themes = append(r.themes, pick.Name+"/"+pick.Mode)

			return func() tea.Msg { return themeKeptMsg{pick: pick} }
		},
		Kept: func() theme.Pick { return r.held }, Folder: "~/Music",
	})

	return r
}

// CountFiles records the folders and returns what the rig finds.
//
// Parameters:
//   - folders: the folders.
//
// Returns:
//   - source.FileCount: the count.
//   - error: the failure set, or nil.
func (r *rig) CountFiles(_ context.Context, folders []string) (source.FileCount, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.counted = append(r.counted, folders)

	return r.found, r.countErr
}

// KeepFolders records the folders kept.
//
// Parameters:
//   - folders: the folders.
//
// Returns:
//   - error: the failure set, or nil.
func (r *rig) KeepFolders(_ context.Context, folders []string) error {
	r.kept = append(r.kept, folders)

	return r.keepErr
}

// Scan counts the scan.
//
// Returns:
//   - source.ScanResult: always the zero ScanResult.
//   - error: always nil.
func (r *rig) Scan(context.Context) (source.ScanResult, error) {
	r.scans++

	return source.ScanResult{}, nil
}

// Set counts a record of the first run dismissed.
//
// Parameters:
//   - key: the setting's key.
//   - args: the value's arguments.
//
// Returns:
//   - settings.Value: always the zero Value.
//   - error: the failure set, or nil.
func (r *rig) Set(_ context.Context, key string, args []string) (settings.Value, error) {
	if key == settings.FirstRunKey && slices.Equal(args, []string{"false"}) {
		r.dismissals++
	}

	return settings.Value{}, r.setErr
}

// focusOn moves the focus to the first control of a kind.
//
// Parameters:
//   - t: the test.
//   - control: the kind of control.
func (r *rig) focusOn(t *testing.T, control control) {
	t.Helper()

	for i, each := range r.dialog.controls() {
		if each == control {
			r.dialog.focus.At = i

			return
		}
	}

	require.Failf(t, "no such control", "%d", control)
}

// resolve finds the theme a pick paints with under a dark terminal, falling back on gofi's family.
//
// Parameters:
//   - themes: the themes to choose from.
//   - pick: the pick.
//
// Returns:
//   - *theme.Theme: the theme.
//   - bool: whether the pick itself was found.
func resolve(themes []*theme.Theme, pick theme.Pick) (*theme.Theme, bool) {
	return (&theme.Resolver{Themes: themes, Detected: theme.Dark}).Resolve(pick)
}

// TestWelcomeControls covers the focus order from the folder to Start. It also covers add folder
// adding an empty folder below the last, which takes the focus and joins the order.
func TestWelcomeControls(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	d := r.dialog

	assert.Equal(t, []control{
		folderControl, addFolderControl, jellyfinControl, navidromeControl, plexControl, radioControl, themeControl, autoControl, darkControl, lightControl, skipControl, startControl,
	}, d.controls())
	assert.Equal(t, folderControl, d.focused())

	_, closed := d.Key(keymap.Enter, "")
	assert.False(t, closed)
	assert.Equal(t, addFolderControl, d.focused())

	d.Key(keymap.Enter, "")
	require.Len(t, d.folders, 2)
	assert.Equal(t, 1, d.focus.At, "the new folder takes the focus")
	assert.Equal(t, len(d.controls()), d.focus.Count)

	d.Key(keymap.PrevFocus, "")
	d.Key(keymap.PrevFocus, "")
	assert.Equal(t, startControl, d.focused(), "the focus goes round to Start")
}

// TestWelcomeKept covers the dialog opening on the pick stored in the settings, and Skip putting
// back the pick stored by then, which a change made elsewhere can have changed.
func TestWelcomeKept(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	assert.Equal(t, theme.Pick{Name: theme.FallbackFamily, Mode: theme.ModeAuto}, r.dialog.pick)

	r.held = theme.Pick{Name: "nord", Mode: theme.ModeDark}

	_, closed := r.dialog.Key(keymap.Esc, "")
	assert.True(t, closed)
	assert.Equal(t, []string{"nord/dark"}, r.applied)
}

// TestWelcomeRelease covers the dialog stopping the count in flight as it is dropped.
func TestWelcomeRelease(t *testing.T) {
	t.Parallel()

	d := newRig(t).dialog
	d.Beneath()

	require.NotNil(t, d.startCount())
	require.NotNil(t, d.cancel)

	d.Release()
	assert.Nil(t, d.cancel)
}
