// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeimport

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	themekeeper "github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/keeper"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// TestDialogReads covers the reads of the file:
//   - typing a path drops the file read before and reads the new one after a pause.
//   - a pause the dialog no longer waits for is dropped.
//   - enter in the field reads at once.
//   - a paste reads after a pause.
//   - a file that is not a theme says why.
func TestDialogReads(t *testing.T) {
	t.Parallel()

	keeper := settings.NewThemeFiles(settings.ThemeImport(t))
	d := newImportTheme(keeperDeps(t, keeper), nil)

	cmd, closed := d.Key("a", "a")
	assert.False(t, closed)
	require.NotNil(t, cmd)

	stale := tickMsg{owner: d, gen: d.gen}
	d.Key("b", "b")

	_, _, ok := d.Land(stale)
	assert.True(t, ok, "a stale pause is the dialog's, and dropped")
	assert.Empty(t, keeper.Reads)

	read, _, _ := d.Land(tickMsg{owner: d, gen: d.gen})
	require.NotNil(t, read)
	d.Land(read())
	assert.Equal(t, []string{"ab"}, keeper.Reads)
	require.NotNil(t, d.imported)

	assert.NotNil(t, d.Paste("c"))
	assert.Nil(t, d.imported, "a change drops the file read")

	read, _ = d.Key(keymap.Enter, "")
	d.Land(read())
	assert.Equal(t, []string{"ab", "abc"}, keeper.Reads)

	keeper.ReadErr = errUnknownFormat
	read, _ = d.Key(keymap.Enter, "")
	d.Land(read())
	assert.Nil(t, d.imported)
	assert.Equal(t, form.ToneFailed, d.status.Tone)

	empty := newImportTheme(keeperDeps(t, keeper), nil)
	cmd, _ = empty.Key(keymap.Enter, "")
	assert.Nil(t, cmd, "an empty path reads nothing")
}

// TestDialogKeeps covers keeping the theme:
//   - Import & apply keeps the adjusted theme, and Keep original the file's colors, and each closes
//     the dialog once kept.
//   - a failed keep says why.
//   - the buttons show "Enter the file" before a file is read.
func TestDialogKeeps(t *testing.T) {
	t.Parallel()

	keeper := settings.NewThemeFiles(settings.ThemeImport(t))
	d := board(t)
	d.deps.Keeper = keeper

	d.focus.At = importControl
	cmd, closed := d.Key(keymap.Enter, "")
	assert.False(t, closed)
	require.NotNil(t, cmd)

	again, _ := d.press()
	assert.Nil(t, again, "a keep in flight is not started twice")

	_, closed, ok := d.Land(cmd())
	assert.True(t, ok)
	assert.True(t, closed)
	assert.Equal(t, []*theme.Theme{d.imported.Adjusted}, keeper.Kept)

	original := board(t)
	original.deps.Keeper = keeper
	original.imported.Original = settings.BuiltinThemes(t)[0]
	original.focus.At = originalControl

	cmd, _ = original.press()
	original.Land(cmd())
	assert.Same(t, original.imported.Original, keeper.Kept[1])

	failing := board(t)
	failing.deps.Keeper = &settings.ThemeFiles{KeepErr: themekeeper.ErrThemeTaken}
	failing.focus.At = importControl

	cmd, _ = failing.press()
	_, closed, _ = failing.Land(cmd())
	assert.False(t, closed)
	assert.Equal(t, form.ToneFailed, failing.status.Tone)

	unread := newImportTheme(keeperDeps(t, keeper), nil)
	unread.focus.At = importControl

	cmd, _ = unread.press()
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: "Enter the file", Tone: form.ToneFailed}, unread.status)
}

// TestCalls covers each of the import's calls returning the dialog that asked and the call's
// number. The dialog takes in its current call and drops its own earlier one, and leaves another
// dialog's call alone.
func TestCalls(t *testing.T) {
	t.Parallel()

	d, other := &importTheme{gen: 2}, &importTheme{gen: 2}

	for _, msg := range []tea.Msg{tickMsg{owner: d, gen: 2}, readMsg{owner: d, gen: 2}, ask.ThemeKeptMsg{Owner: d, Gen: 2}} {
		current, mine := dialog.Claim(d, 2, msg)
		assert.True(t, current, "%T", msg)
		assert.True(t, mine, "%T", msg)

		_, mine = dialog.Claim(other, 2, msg)
		assert.False(t, mine, "another dialog's %T", msg)
	}

	current, mine := dialog.Claim(d, 2, tickMsg{owner: d, gen: 1})
	assert.False(t, current, "an earlier call")
	assert.True(t, mine)
}

// errUnknownFormat is the importer's refusal of a file that is no theme it reads.
var errUnknownFormat = errors.New("not a gofi, Ghostty, base16 or base24 theme")
