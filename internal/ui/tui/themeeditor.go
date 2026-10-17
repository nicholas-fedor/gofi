// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"image/color"
	"maps"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	confirmdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/confirm"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// themeEditor is the theme editor, a flow dialog over the Settings view that makes a new theme
// from a copy of another, or changes a theme the user saved: its name, Dark or Light, and the
// color of each of the 20 tokens, through a hex field and R, G and B steppers. The whole screen
// paints in the theme as it is edited, and the contrast policy is checked as it changes. Save
// keeps the theme in the themes directory, and Cancel, after asking when anything changed, puts
// back the theme that painted the screen before.
//
// The editor is wider than the compact layout, so it shows only in the full layout. In a smaller
// window it keeps its edits and shows them again once the window grows back.
//
// A themeEditor holds no lock, so only the update loop may use it. Its save runs outside the
// loop and hands its outcome back as a message for land.
type themeEditor struct {
	// keeper keeps the theme saved.
	keeper ThemeKeeper
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// paint repaints the screen, which paints in the draft while the editor is open.
	paint func()
	// draft is the theme as edited.
	draft *theme.Theme
	// confirm is the Discard changes dialog over the editor, or nil.
	confirm *confirmdialog.Dialog
	// start holds each token's color as the editor opened, as a theme file gives it.
	start map[theme.Token]string
	// values holds each token's color as edited, as a theme file gives it.
	values map[theme.Token]string
	// status is the status line of a refused or failed save, which shows in place of the
	// contrast check until the next edit.
	status form.Status
	// title is the title, New theme or Edit theme.
	title string
	// id is the ID of the theme changed in place, or "" for a new theme, whose ID its name gives.
	id string
	// startName is the name as the editor opened.
	startName string
	// taken are the themes there are, but the one changed in place, whose IDs and names the
	// theme must not take.
	taken []*theme.Theme
	// modes are the appearances the editor offers, in the order it shows them.
	modes []theme.Appearance
	// name is the Name field.
	name form.Input
	// hex is the field of the color of the token under the cursor.
	hex form.Input
	// focus is the control in focus.
	focus form.Focus
	// cursor is the token under the cursor, as its place in design order.
	cursor int
	// appearance is the appearance chosen.
	appearance theme.Appearance
	// startAppearance is the appearance as the editor opened.
	startAppearance theme.Appearance
	// gen numbers the saves, so the outcome of one the editor no longer waits for is dropped.
	gen uint64
	// busy reports whether the theme is being saved.
	busy bool
	// discarded reports whether Discard was pressed, which closes the editor.
	discarded bool
}

// editorSeed is what the theme editor opens with.
type editorSeed struct {
	// keeper keeps the theme saved.
	keeper ThemeKeeper
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// paint repaints the screen.
	paint func()
	// from is the theme the editor starts from.
	from *theme.Theme
	// themes are the themes there are, from among them.
	themes []*theme.Theme
	// replace reports whether the editor changes from in place, rather than making a copy.
	replace bool
}

// Controls of the theme editor, in focus order.
const (
	// editorNameControl is the Name field.
	editorNameControl = iota
	// editorModeControl is the Dark and Light choice.
	editorModeControl
	// editorListControl is the token list.
	editorListControl
	// editorHexControl is the hex field of the token under the cursor.
	editorHexControl
	// editorRedControl is the R stepper.
	editorRedControl
	// editorGreenControl is the G stepper.
	editorGreenControl
	// editorBlueControl is the B stepper.
	editorBlueControl
	// editorCancelControl is Cancel.
	editorCancelControl
	// editorSaveControl is Save.
	editorSaveControl
	// editorControls is how many controls take focus.
	editorControls
)

// The editor's copy, from its boards.
const (
	// newThemeTitle is the title of the editor of a new theme.
	newThemeTitle = "New theme"
	// editThemeTitle is the title of the editor of a theme the user saved.
	editThemeTitle = "Edit theme"
	// copySuffix follows the name of the theme a new theme copies.
	copySuffix = " copy"
	// editorKeysCopy is the key line.
	editorKeysCopy = "↑ ↓ token · enter edit · tab next · ctrl+s save · esc cancel"
	// discardTitle is the title of the dialog that asks before the edits are dropped.
	discardTitle = "Discard changes"
	// discardCopy is the button that drops the edits.
	discardCopy = "Discard"
	// changedCopy follows the count of the colors changed.
	changedCopy = " changed"
	// colourCopy counts one color changed, in the board's spelling.
	//nolint:misspell // The board spells it so.
	colourCopy = "colour"
	// coloursCopy counts the colors changed, in the board's spelling.
	//nolint:misspell // The board spells it so.
	coloursCopy = "colours"
	// editorSaveKey saves the theme from any control. It is the source menu's key, which the
	// editor shadows while it takes every key.
	editorSaveKey = keymap.SourceMenu
	// channelMax is the greatest value of a color channel.
	channelMax = 255
	// tokenColumnRows is how many tokens each column of the list holds.
	tokenColumnRows = 10
)

// The editor is an open dialog that names its blank rows, draws Discard changes over itself,
// and shows only in the full layout.
var (
	_ dialog.Dialog     = (*themeEditor)(nil)
	_ dialog.GapLister  = (*themeEditor)(nil)
	_ dialog.OverDrawer = (*themeEditor)(nil)
	_ dialog.FullOnly   = (*themeEditor)(nil)
)

// newThemeEditor returns the editor of a copy of a theme, named after it with copy, or of a
// theme the user saved, as it is. The token list has focus with the cursor on the first token.
//
// Parameters:
//   - seed: what the editor opens with.
//
// Returns:
//   - *themeEditor: the editor.
func newThemeEditor(seed *editorSeed) *themeEditor {
	from := seed.from
	values := make(map[theme.Token]string, len(theme.Tokens()))

	for _, tok := range theme.Tokens() {
		values[tok] = from.Value(tok)
	}

	editor := &themeEditor{
		keeper:          seed.keeper,
		run:             seed.run,
		paint:           seed.paint,
		draft:           from,
		confirm:         nil,
		start:           maps.Clone(values),
		values:          values,
		status:          form.Status{Text: "", Tone: form.ToneNone},
		title:           newThemeTitle,
		id:              "",
		startName:       from.Name + copySuffix,
		taken:           slices.Clone(seed.themes),
		modes:           []theme.Appearance{theme.Dark, theme.Light},
		name:            form.Input{},
		hex:             form.Input{},
		focus:           form.Focus{At: editorListControl, Count: editorControls},
		cursor:          0,
		appearance:      from.Appearance,
		startAppearance: from.Appearance,
		gen:             0,
		busy:            false,
		discarded:       false,
	}

	if seed.replace {
		editor.title, editor.id, editor.startName = editThemeTitle, from.ID, from.Name
		editor.taken = slices.DeleteFunc(editor.taken, func(th *theme.Theme) bool { return th.ID == from.ID })
	}

	if from.Appearance == theme.Auto {
		editor.modes = []theme.Appearance{theme.Auto, theme.Dark, theme.Light}
	}

	editor.name = form.NewInput(editor.startName)
	editor.redraft()
	editor.syncHex()

	return editor
}

// FullOnly marks the editor as a dialog that shows only in the full layout.
func (d *themeEditor) FullOnly() {}

// changed reports whether anything changed since the editor opened: a color, the name or the
// appearance.
//
// Returns:
//   - bool: whether the theme changed.
func (d *themeEditor) changed() bool {
	return d.changes() > 0 || d.name.Text() != d.startName || d.appearance != d.startAppearance
}

// changes returns how many tokens have a color other than the one the editor opened with.
//
// Returns:
//   - int: the count.
func (d *themeEditor) changes() int {
	count := 0

	for _, tok := range theme.Tokens() {
		if d.values[tok] != d.start[tok] {
			count++
		}
	}

	return count
}

// moveCursor puts the cursor on another token and shows its color in the hex field.
//
// Parameters:
//   - at: the token's place in design order, kept within the list.
func (d *themeEditor) moveCursor(at int) {
	d.cursor = min(max(at, 0), len(theme.Tokens())-1)
	d.syncHex()
}

// nudge moves a channel of the color of the token under the cursor by step, within 0 to 255,
// and shows the new color in the hex field. A color the terminal sets has no channels to move.
//
// Parameters:
//   - channel: 0 for red, 1 for green, 2 for blue.
//   - step: how far, -1 or 1.
func (d *themeEditor) nudge(channel, step int) {
	rgb, ok := d.rgb()
	if !ok {
		return
	}

	channels := []*uint8{&rgb.R, &rgb.G, &rgb.B}

	*channels[channel] = uint8(min(max(int(*channels[channel])+step, 0), channelMax))

	if d.setValue(theme.Hex(rgb)) {
		d.syncHex()
	}
}

// redraft builds the draft from the name, the appearance and the colors.
//
// Returns:
//   - bool: false when a color is not one a theme file takes, which leaves the draft as it was.
func (d *themeEditor) redraft() bool {
	id := d.id
	if id == "" {
		id = theme.Slug(d.name.Text())
	}

	draft, err := theme.New(id, d.name.Text(), d.appearance, d.values)
	if err != nil {
		return false
	}

	d.draft = draft

	return true
}

// rgb returns the fixed color of the token under the cursor.
//
// Returns:
//   - [color.RGBA]: the color.
//   - bool: false when the token takes a color the terminal sets.
func (d *themeEditor) rgb() (color.RGBA, bool) {
	return d.draft.RGB(d.token())
}

// setValue gives the token under the cursor a color, when it is one a theme file takes, and
// repaints the screen with it.
//
// Parameters:
//   - value: the color, as "#RRGGBB" in either case, an ANSI color name or "default".
//
// Returns:
//   - bool: whether the color was taken.
func (d *themeEditor) setValue(value string) bool {
	tok := d.token()
	before := d.values[tok]

	d.values[tok] = value
	if !d.redraft() {
		d.values[tok] = before

		return false
	}

	d.values[tok] = d.draft.Value(tok)
	d.status = form.Status{Text: "", Tone: form.ToneNone}

	d.paint()

	return true
}

// syncHex puts the color of the token under the cursor in the hex field, dropping what the
// field held.
func (d *themeEditor) syncHex() {
	d.hex = form.NewInput(d.values[d.token()])
}

// token returns the token under the cursor.
//
// Returns:
//   - theme.Token: the token.
func (d *themeEditor) token() theme.Token {
	return theme.Tokens()[d.cursor]
}
