// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// boardThemeFile is the file the Import theme board names.
const boardThemeFile = "~/.config/ghostty/themes/rose-pine-moon"

// fakeThemeKeeper reads every file as imported and records the themes kept, saved and exported.
type fakeThemeKeeper struct {
	// readErr is what every read returns.
	readErr error
	// saveErr is what every save of the theme editor returns.
	saveErr error
	// keepErr is what every keep returns.
	keepErr error
	// exportErr is what every export returns.
	exportErr error
	// loadErr is what every load of the themes directory returns.
	loadErr error
	// imported is what every read gives.
	imported *theme.Imported
	// exportPath is the path every export gives.
	exportPath string
	// savePath is the path every save of the theme editor gives.
	savePath string
	// created are the themes the theme editor saved as new.
	created []*theme.Theme
	// replaced are the themes the theme editor saved over their own files.
	replaced []*theme.Theme
	// reads are the paths read.
	reads []string
	// kept are the themes kept.
	kept []*theme.Theme
	// exported are the themes exported.
	exported []*theme.Theme
	// loaded is what every load of the themes directory gives.
	loaded []*theme.Theme
	// loads is how many times the themes directory was loaded.
	loads int
}

// CreateTheme records the theme and returns savePath, or saveErr.
func (f *fakeThemeKeeper) CreateTheme(_ context.Context, th *theme.Theme) (string, error) {
	f.created = append(f.created, th)

	if f.saveErr != nil {
		return "", f.saveErr
	}

	return f.savePath, nil
}

// ReplaceTheme records the theme and returns savePath, or saveErr.
func (f *fakeThemeKeeper) ReplaceTheme(_ context.Context, th *theme.Theme) (string, error) {
	f.replaced = append(f.replaced, th)

	if f.saveErr != nil {
		return "", f.saveErr
	}

	return f.savePath, nil
}

// ExportTheme records the theme and returns exportPath, or exportErr.
func (f *fakeThemeKeeper) ExportTheme(_ context.Context, th *theme.Theme) (string, error) {
	f.exported = append(f.exported, th)

	if f.exportErr != nil {
		return "", f.exportErr
	}

	return f.exportPath, nil
}

// KeepTheme records the theme and returns keepErr.
func (f *fakeThemeKeeper) KeepTheme(_ context.Context, th *theme.Theme) error {
	f.kept = append(f.kept, th)

	return f.keepErr
}

// LoadThemes counts the load and returns loaded, with loadErr.
func (f *fakeThemeKeeper) LoadThemes(context.Context) ([]*theme.Theme, error) {
	f.loads++

	return f.loaded, f.loadErr
}

// ReadTheme records the path and returns imported, or readErr.
func (f *fakeThemeKeeper) ReadTheme(_ context.Context, path string, _ []*theme.Theme) (*theme.Imported, error) {
	f.reads = append(f.reads, path)

	if f.readErr != nil {
		return nil, f.readErr
	}

	return f.imported, nil
}

// boardImport returns the import the Import theme board shows: Rosé Pine Moon from Ghostty,
// dark, with its dim text and error adjusted for contrast.
func boardImport(t *testing.T) *theme.Imported {
	t.Helper()

	rose, err := theme.Resolve(builtinThemes(t), "rose-pine-moon", theme.Dark)
	require.NoError(t, err)

	return &theme.Imported{
		Original: rose, Adjusted: rose, Format: theme.FormatGhostty, Unmet: nil,
		Adjustments: []theme.Adjustment{
			{Token: theme.TextDim, Before: 3.85, After: 4.62},
			{Token: theme.Error, Before: 4.12, After: 4.71},
		},
	}
}

// builtinThemes returns the built-in themes.
func builtinThemes(t *testing.T) []*theme.Theme {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	return themes
}

// themeImportBoard returns the Import theme dialog as its board shows it: the file named, read,
// and the field in focus.
func themeImportBoard(t *testing.T) *themeImportDialog {
	t.Helper()

	d := newThemeImportDialog(&fakeThemeKeeper{imported: boardImport(t)}, testRun(t), builtinThemes(t))
	d.file = form.NewInput(boardThemeFile)
	d.imported = boardImport(t)

	return d
}

// TestThemeImportReads covers typing a path, which drops the file read before and reads the new
// one after a pause, a pause the dialog no longer waits for dropped, enter in the field reading
// at once, a paste reading after a pause, and a file that is not a theme saying why.
func TestThemeImportReads(t *testing.T) {
	t.Parallel()

	keeper := &fakeThemeKeeper{imported: boardImport(t)}
	d := newThemeImportDialog(keeper, testRun(t), nil)

	cmd, closed := d.Key("a", "a")
	assert.False(t, closed)
	require.NotNil(t, cmd)

	stale := themeTickMsg{owner: d, gen: d.gen}
	d.Key("b", "b")

	_, _, ok := d.Land(stale)
	assert.True(t, ok, "a stale pause is the dialog's, and dropped")
	assert.Empty(t, keeper.reads)

	read, _, _ := d.Land(themeTickMsg{owner: d, gen: d.gen})
	require.NotNil(t, read)
	d.Land(read())
	assert.Equal(t, []string{"ab"}, keeper.reads)
	require.NotNil(t, d.imported)

	assert.NotNil(t, d.Paste("c"))
	assert.Nil(t, d.imported, "a change drops the file read")

	read, _ = d.Key(keymap.Enter, "")
	d.Land(read())
	assert.Equal(t, []string{"ab", "abc"}, keeper.reads)

	keeper.readErr = theme.ErrUnknownFormat
	read, _ = d.Key(keymap.Enter, "")
	d.Land(read())
	assert.Nil(t, d.imported)
	assert.Equal(t, form.ToneFailed, d.status.Tone)

	empty := newThemeImportDialog(keeper, testRun(t), nil)
	cmd, _ = empty.Key(keymap.Enter, "")
	assert.Nil(t, cmd, "an empty path reads nothing")
}

// TestThemeImportKeeps covers Import & apply keeping the adjusted theme and Keep original the
// file's colors, each closing the dialog once kept, a failed keep saying why, and the buttons
// asking for the file before one is read.
func TestThemeImportKeeps(t *testing.T) {
	t.Parallel()

	keeper := &fakeThemeKeeper{imported: boardImport(t)}
	d := themeImportBoard(t)
	d.keeper = keeper

	d.focus.At = themeImportControl
	cmd, closed := d.Key(keymap.Enter, "")
	assert.False(t, closed)
	require.NotNil(t, cmd)

	again, _ := d.press()
	assert.Nil(t, again, "a keep in flight is not started twice")

	_, closed, ok := d.Land(cmd())
	assert.True(t, ok)
	assert.True(t, closed)
	assert.Equal(t, []*theme.Theme{d.imported.Adjusted}, keeper.kept)

	original := themeImportBoard(t)
	original.keeper = keeper
	original.imported.Original = builtinThemes(t)[0]
	original.focus.At = themeOriginalControl

	cmd, _ = original.press()
	original.Land(cmd())
	assert.Same(t, original.imported.Original, keeper.kept[1])

	failing := themeImportBoard(t)
	failing.keeper = &fakeThemeKeeper{keepErr: theme.ErrThemeTaken}
	failing.focus.At = themeImportControl

	cmd, _ = failing.press()
	_, closed, _ = failing.Land(cmd())
	assert.False(t, closed)
	assert.Equal(t, form.ToneFailed, failing.status.Tone)

	unread := newThemeImportDialog(keeper, testRun(t), nil)
	unread.focus.At = themeImportControl

	cmd, _ = unread.press()
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: "Enter the file", Tone: form.ToneFailed}, unread.status)
}

// TestThemeImportKeys covers esc and Cancel closing the dialog, keys that edit nothing while a
// button has focus, a paste there, and messages that are not the dialog's.
func TestThemeImportKeys(t *testing.T) {
	t.Parallel()

	d := themeImportBoard(t)

	_, closed := d.Key(keymap.Esc, "")
	assert.True(t, closed)

	d.focus.At = themeCancelControl
	_, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed)

	cmd, closed := d.Key("x", "x")
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Nil(t, d.Paste("x"))
	assert.Equal(t, boardThemeFile, d.file.Text())

	_, _, ok := d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)

	d.Release()
}

// TestReadStatus covers the status line of a theme that reads well as it is, one with a color
// adjusted, and one that stays hard to read.
func TestReadStatus(t *testing.T) {
	t.Parallel()

	imported := boardImport(t)
	assert.Equal(t, form.Status{Text: "Readable · 2 colours adjusted for contrast", Tone: form.ToneDone}, readStatus(imported)) //nolint:misspell // The board spells it so.

	imported.Adjustments = imported.Adjustments[:1]
	assert.Equal(t, form.Status{Text: "Readable · 1 colour adjusted for contrast", Tone: form.ToneDone}, readStatus(imported)) //nolint:misspell // The board spells it so.

	imported.Adjustments = nil
	assert.Equal(t, form.Status{Text: readableCopy, Tone: form.ToneDone}, readStatus(imported))

	imported.Unmet = []theme.Rule{{FG: theme.Text, BG: theme.Background, Min: 7}}
	assert.Equal(t, form.Status{Text: "Hard to read · 1 pair below the contrast policy", Tone: form.ToneFailed}, readStatus(imported))
}

// TestThemeImportCalls covers each of the import's calls naming the dialog that asked and the
// call's number: the dialog takes in its current call, drops its own earlier one, and leaves
// another dialog's call alone.
func TestThemeImportCalls(t *testing.T) {
	t.Parallel()

	d, other := &themeImportDialog{gen: 2}, &themeImportDialog{gen: 2}

	for _, msg := range []tea.Msg{themeTickMsg{owner: d, gen: 2}, themeReadMsg{owner: d, gen: 2}, themeKeptMsg{owner: d, gen: 2}} {
		current, mine := dialog.Claim(d, 2, msg)
		assert.True(t, current, "%T", msg)
		assert.True(t, mine, "%T", msg)

		_, mine = dialog.Claim(other, 2, msg)
		assert.False(t, mine, "another dialog's %T", msg)
	}

	current, mine := dialog.Claim(d, 2, themeTickMsg{owner: d, gen: 1})
	assert.False(t, current, "an earlier call")
	assert.True(t, mine)
}
