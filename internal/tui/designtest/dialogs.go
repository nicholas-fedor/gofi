// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// The flow boards' dialogs.
const (
	// boardWidth is how wide the 120x36 boards are.
	boardWidth = 120
	// boardDialogRows is how many rows of the 120x36 boards lie above the player, where the
	// dialogs show.
	boardDialogRows = 30
	// BoardPassword is the password the Add Navidrome / Subsonic board masks: twelve characters.
	BoardPassword = "hunter2hunte"
)

// DialogArea returns where the dialogs show on the 120x36 boards: every row above the player,
// across the whole width.
//
// Returns:
//   - layout.Rect: the area.
func DialogArea() layout.Rect {
	return layout.Rect{Col: 0, Row: 0, Width: boardWidth, Height: boardDialogRows}
}

// Run returns how a dialog's calls run in the tests: as a command that calls the work at once,
// under the test's context.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - func(func(context.Context) tea.Msg) tea.Cmd: turns work into its command.
func Run(t *testing.T) func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
	t.Helper()

	return func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
		return func() tea.Msg { return fn(t.Context()) }
	}
}

// Keys hands each key to a dialog, with the text a key of one character types.
//
// Parameters:
//   - t: the test.
//   - open: the dialog.
//   - keys: the keys.
func Keys(t *testing.T, open dialog.Dialog, keys ...string) {
	t.Helper()

	for _, key := range keys {
		text := ""
		if len([]rune(key)) == 1 {
			text = key
		}

		open.Key(key, text)
	}
}

// Landed runs a dialog's call and hands its outcome to the dialog. It fails the test unless the
// dialog takes it. It returns whether the dialog closed.
//
// Parameters:
//   - t: the test.
//   - open: the dialog.
//   - cmd: the call.
//
// Returns:
//   - bool: whether the dialog closed.
func Landed(t *testing.T, open dialog.Dialog, cmd tea.Cmd) bool {
	t.Helper()

	require.NotNil(t, cmd)

	_, closed, ok := open.Land(cmd())
	require.True(t, ok)

	return closed
}

// Masks reports whether an empty field shows a bullet for each character typed into it, as a
// password field does.
//
// It types an x into a copy of the field. A field that masks shows no x however it is drawn. The
// field must be empty, since a copy of a field with text shares the text the typing overwrites.
// So Masks fails the test for a field that holds text.
//
// Parameters:
//   - tb: the test.
//   - field: the field.
//
// Returns:
//   - bool: whether the field masks what is typed into it.
func Masks(tb testing.TB, field form.Input) bool {
	tb.Helper()

	before, after := field.Shown()
	require.Empty(tb, before+after, "the field holds no text")

	field.Insert("x")

	before, after = field.Shown()

	return !strings.Contains(before+after, "x")
}

// Now returns the time the boards' clocks read, from which their countdowns and the ages they
// show count.
//
// Returns:
//   - [time.Time]: the time.
func Now() time.Time {
	return time.Date(2026, time.October, 9, 12, 0, 0, 0, time.UTC)
}

// AssertSignIn checks that msg asks for the sign-in to the source with key again.
//
// It fails the test at once when msg asks for no sign-in.
//
// Parameters:
//   - tb: the test.
//   - key: the source's key.
//   - msg: the message.
func AssertSignIn(tb testing.TB, key string, msg tea.Msg) {
	tb.Helper()

	asked, ok := msg.(ask.SignInSourceMsg)
	require.True(tb, ok, "%T asks for no sign-in", msg)
	assert.Equal(tb, key, asked.Source.Key)
}
