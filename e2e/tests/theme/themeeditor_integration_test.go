// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package theme_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// The accent the theme editor tests give the copy of gofi Dark, as the boards do.
const (
	// editorAccent is the accent typed into the hex field.
	editorAccent = "#7BD88F"
	// accentRow is the accent's place in the token list, from "bg" at the top.
	accentRow = 8
)

// openThemeEditor opens Settings, then the theme editor with n on the theme under the cursor,
// gofi Dark. It moves the cursor down to the accent and types #7BD88F over its color in the hex
// field.
//
// Parameters:
//   - t: the test.
//   - tui: the running gofi.
func openThemeEditor(t *testing.T, tui *harness.TUI) {
	t.Helper()

	tui.Press(",")
	tui.WaitForFunc(t, "the Settings view", suite.ContainsAll("gofi › Settings › Appearance", "New theme…"), suite.ScreenTimeout)

	tui.Press("n")
	tui.WaitForFunc(t, "the theme editor", suite.ContainsAll("╭─ New theme ─", "Name   gofi Dark copy", "✓ Readable"),
		suite.ScreenTimeout)

	for range accentRow {
		tui.Press("down")
	}

	tui.Press("enter", "ctrl+u")
	tui.Type(editorAccent)
	tui.WaitFor(t, "accent           "+editorAccent+"▏", suite.ScreenTimeout)
}

// TestThemeEditorSaves covers making a theme in the TUI:
//   - n in Settings opens the theme editor on a copy of gofi Dark.
//   - the accent typed into the hex field paints at once, as the editor's title in the accent
//     shows.
//   - ctrl+s saves the theme as gofi TOML in the themes directory with the new accent.
//   - a toast shows the file's path.
//   - the Settings view lists the copy in use.
func TestThemeEditorSaves(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)
	openThemeEditor(t, tui)
	tui.Snapshot("theme-editor")

	col, row := tui.Locate("New theme ─")
	tui.WaitForFunc(t, "the preview's accent", func([]string) bool {
		title, ok := tui.Term().Cell(col, row)

		return ok && isRGB(title.Fg, 0x7B, 0xD8, 0x8F)
	}, suite.ScreenTimeout)

	tui.Press("ctrl+s")
	tui.WaitForFunc(t, "the theme saved", func(screen []string) bool {
		return !terminal.Contains(screen, "╭─ New theme ─") && terminal.Contains(screen, "Saved theme gofi Dark copy") &&
			terminal.Contains(screen, "gofi/themes/gofi-dark-copy.toml") &&
			terminal.Contains(screen, "● gofi Dark copy") && terminal.Contains(screen, "gofi Dark copy ▾")
	}, suite.ScreenTimeout)
	tui.Snapshot("theme-saved")

	data, err := os.ReadFile(filepath.Join(tui.Term().Sandbox().Root, "config", "gofi", "themes", "gofi-dark-copy.toml"))
	require.NoError(t, err)
	assert.Contains(t, string(data), `name = "gofi Dark copy"`)
	assert.Contains(t, string(data), `accent = "`+editorAccent+`"`)
	assert.Contains(t, string(data), `bg = "#0E1416"`, "the other colors are gofi Dark's")
}

// TestThemeEditorDiscards covers esc in the theme editor after a change:
//   - esc asks first with Discard changes, which counts the colors changed.
//   - n goes back to the editor with the edit.
//   - Discard closes the editor without saving anything.
func TestThemeEditorDiscards(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)
	openThemeEditor(t, tui)

	tui.Press("esc")
	tui.WaitForFunc(t, "the discard confirm", suite.ContainsAll("╭─ Discard changes ─",
		"gofi Dark copy · 1 colour changed", "Cancel    Discard"), suite.ScreenTimeout) //nolint:misspell // The board spells it so.

	tui.Press("n")
	tui.WaitForFunc(t, "the editor again", func(screen []string) bool {
		return !terminal.Contains(screen, "Discard changes") && terminal.Contains(screen, editorAccent+"▏")
	}, suite.ScreenTimeout)

	tui.Press("esc")
	tui.WaitFor(t, "╭─ Discard changes ─", suite.ScreenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "the editor closed", func(screen []string) bool {
		return !terminal.Contains(screen, "New theme ─") && terminal.Contains(screen, "gofi › Settings › Appearance")
	}, suite.ScreenTimeout)

	_, err := os.Stat(filepath.Join(tui.Term().Sandbox().Root, "config", "gofi", "themes", "gofi-dark-copy.toml"))
	assert.ErrorIs(t, err, os.ErrNotExist, "nothing was saved")
}
