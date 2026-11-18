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

// rig is a Welcome dialog wired to fakes that record what it counts, previews and keeps. The rig
// is the dialog's setup of the folders and its settings.
type rig struct {
	// countErr fails the counts when set.
	countErr error
	// keepErr fails the keep of the folders when set.
	keepErr error
	// setErr fails the record of the dismissal when set.
	setErr error
	// dialog is the dialog.
	dialog *Dialog
	// found is what the counts find.
	found source.FileCount
	// held is the pick the settings hold.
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

// The rig counts, keeps and scans the folders and records the dismissal.
var (
	_ Setup  = (*rig)(nil)
	_ Setter = (*rig)(nil)
)

// errFake is the failure the rig's calls return when a test asks them to fail.
var errFake = errors.New("fake failure")

// Board values.
const (
	// boardFiles is the number of audio files the first run board counts in ~/Music.
	boardFiles = 8412
)

// newRig returns the Welcome dialog over ~/Music, with gofi's theme following a dark terminal.
// Its counts find 8,412 audio files, and it keeps the theme and the dismissal. Its calls run at
// once.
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
	r.dialog = New(rt, &Deps{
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

// CountFiles records the folders and answers with what the rig finds.
func (r *rig) CountFiles(_ context.Context, folders []string) (source.FileCount, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.counted = append(r.counted, folders)

	return r.found, r.countErr
}

// KeepFolders records the folders kept.
func (r *rig) KeepFolders(_ context.Context, folders []string) error {
	r.kept = append(r.kept, folders)

	return r.keepErr
}

// Scan counts the scan.
func (r *rig) Scan(context.Context) (source.ScanResult, error) {
	r.scans++

	return source.ScanResult{}, nil
}

// Set counts a record of the first run dismissed.
func (r *rig) Set(_ context.Context, key string, args []string) (settings.Value, error) {
	if key == settings.FirstRunKey && slices.Equal(args, []string{"false"}) {
		r.dismissals++
	}

	return settings.Value{}, r.setErr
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

// resolve finds the theme a pick paints with under a dark terminal, as the TUI does. It falls
// back on gofi's family.
func resolve(themes []*theme.Theme, pick theme.Pick) (*theme.Theme, bool) {
	return (&theme.Resolver{Themes: themes, Detected: theme.Dark}).Resolve(pick)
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

// TestWelcomeControls covers the focus order from the folder to Start. It also covers add folder
// adding an empty folder below the last, which takes the focus and joins the order.
func TestWelcomeControls(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	d := r.dialog

	assert.Equal(t, []Control{
		Folder, AddFolder, Jellyfin, Navidrome, Plex, Radio, Theme, Auto, Dark, Light, Skip, Start,
	}, d.controls())
	assert.Equal(t, Folder, d.Focused())

	_, closed := d.Key(keymap.Enter, "")
	assert.False(t, closed)
	assert.Equal(t, AddFolder, d.Focused())

	d.Key(keymap.Enter, "")
	require.Len(t, d.folders, 2)
	assert.Equal(t, 1, d.focus.At, "the new folder takes the focus")
	assert.Equal(t, len(d.controls()), d.focus.Count)

	d.Key(keymap.PrevFocus, "")
	d.Key(keymap.PrevFocus, "")
	assert.Equal(t, Start, d.Focused(), "the focus goes round to Start")
}

// TestWelcomeKept covers the dialog opening on the pick the settings hold, and Skip putting back
// the pick they hold by then, which a change made elsewhere can have changed.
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

	require.NotNil(t, d.Count())
	require.NotNil(t, d.cancel)

	d.Release()
	assert.Nil(t, d.cancel)
}
