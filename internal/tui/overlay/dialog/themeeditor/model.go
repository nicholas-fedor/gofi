// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	"context"
	"maps"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	confirmdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/confirm"
)

// Keeper keeps the themes the editor saves in the themes directory, with its calls run outside the
// update loop.
type Keeper interface {
	// CreateTheme keeps a theme the editor made, in a new file, and returns the file's path.
	CreateTheme(ctx context.Context, th *theme.Theme) (string, error)
	// ReplaceTheme keeps a theme the editor changed, over its own file, and returns the file's
	// path.
	ReplaceTheme(ctx context.Context, th *theme.Theme) (string, error)
}

// editorDeps is what the editor calls outside itself.
type editorDeps struct {
	// Keeper keeps the theme saved.
	Keeper Keeper
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
	// Paint repaints the screen, which paints in the draft while the editor is open.
	Paint func()
}

// editor is the theme editor, a dialog over the Settings view.
//
// It makes a new theme from a copy of another, or changes a theme the user saved.
//
// It edits the theme's name, its Dark or Light choice, and the color of each of the 20 tokens. A hex
// field and R, G, and B steppers set each color.
//
// The whole screen paints in the theme as it is edited, and the contrast policy is checked as it
// changes.
//
// Save keeps the theme in the themes directory. Cancel asks first when anything changed and then puts
// back the theme that painted the screen before.
//
// The editor is wider than the compact layout, so it shows only in the full layout. In a smaller
// window it keeps its edits and shows them again once the window grows back.
//
// An editor holds no lock, so only the update loop may use it. Its save runs outside the loop and
// hands its outcome back as a message for Land.
type editor struct {
	// deps keeps the theme saved, runs the save, and repaints the screen.
	deps editorDeps
	// draft is the theme as edited.
	draft *theme.Theme
	// confirm is the Discard changes dialog over the editor, or nil.
	confirm *confirmdialog.Dialog
	// start maps each token to its color as the editor opened.
	start map[theme.Token]string
	// values maps each token to its color as edited.
	values map[theme.Token]string
	// status is the status line of a refused or failed save, which shows in place of the contrast
	// check until the next edit.
	status form.Status
	// title is the title, New theme or Edit theme.
	title string
	// id is the ID of the theme changed in place, or "" for a new theme, whose ID its name gives.
	id string
	// startName is the name as the editor opened.
	startName string
	// taken are the themes there are, but the one changed in place. The theme must not take their
	// IDs and names.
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
	// gen numbers the saves, so the outcome of one the editor has stopped waiting for is dropped.
	gen uint64
	// busy reports whether the theme is being saved.
	busy bool
	// discarded reports whether Discard was pressed, which closes the editor.
	discarded bool
}

// editorName names the editor in the toast that says how large the window must be.
const editorName = "Theme editor"

// Controls of the theme editor, in focus order, which its presses and the editor's
// [dialog.EditorZone] tags count in.
const (
	// nameControl is the Name field.
	nameControl = iota
	// modeControl is the Dark and Light choice.
	modeControl
	// listControl is the token list.
	listControl
	// hexControl is the hex field of the token under the cursor.
	hexControl
	// redControl is the R stepper.
	redControl
	// greenControl is the G stepper.
	greenControl
	// blueControl is the B stepper.
	blueControl
	// cancelControl closes the editor without saving.
	cancelControl
	// saveControl keeps the theme and closes the editor.
	saveControl
	// controls is how many controls take focus.
	controls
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
	// channelMax is the greatest value of a color channel.
	channelMax = 255
	// tokenColumnRows is how many tokens each column of the list has.
	tokenColumnRows = 10
)

// The editor is an open dialog that lists its blank rows. It draws Discard changes over itself
// and shows only in the full layout. The screen paints in its draft, and it takes the clicks on
// its own zones.
var (
	_ dialog.Dialog   = (*editor)(nil)
	_ box.GapLister   = (*editor)(nil)
	_ box.OverDrawer  = (*editor)(nil)
	_ dialog.FullOnly = (*editor)(nil)
	_ dialog.Drafter  = (*editor)(nil)
	_ dialog.Tagged   = (*editor)(nil)
)

// newCopy returns the editor of a copy of a theme, named after it with copy. The token list has
// focus with the cursor on the first token.
//
// Parameters:
//   - deps: the keeper, how its save runs, and how the screen repaints.
//   - from: the theme the copy starts from.
//   - themes: the themes there are, whose IDs and names the copy must not take.
//
// Returns:
//   - *editor: the editor.
func newCopy(deps editorDeps, from *theme.Theme, themes []*theme.Theme) *editor {
	return newDialog(deps, from, slices.Clone(themes), newThemeTitle, "", from.Name+copySuffix)
}

// newEdit returns the editor of a theme the user saved. A save writes over the theme in its own
// file. The token list has focus with the cursor on the first token.
//
// Parameters:
//   - deps: the keeper, how its save runs, and how the screen repaints.
//   - from: the theme.
//   - themes: the themes there are, from among them. The theme's own ID and name remain available
//     to it.
//
// Returns:
//   - *editor: the editor.
func newEdit(deps editorDeps, from *theme.Theme, themes []*theme.Theme) *editor {
	taken := slices.DeleteFunc(slices.Clone(themes), func(th *theme.Theme) bool { return th.ID == from.ID })

	return newDialog(deps, from, taken, editThemeTitle, from.ID, from.Name)
}

// Changed reports whether anything changed since the editor opened: a color, the name, or the
// appearance.
//
// Returns:
//   - bool: whether the theme changed.
func (d *editor) Changed() bool {
	return d.changes() > 0 || d.name.Text() != d.startName || d.appearance != d.startAppearance
}

// Draft returns the theme as edited, which the screen paints in while the editor is open.
//
// Returns:
//   - *theme.Theme: the draft.
func (d *editor) Draft() *theme.Theme {
	return d.draft
}

// FullOnly marks the editor as a dialog that shows only in the full layout, and names it.
//
// Returns:
//   - string: the editor's name, Theme editor.
func (d *editor) FullOnly() string {
	return editorName
}

// Land takes in the outcome of the save the editor waits for:
//   - a saved theme closes the editor.
//   - a name or an ID another theme took meanwhile says so.
//   - any other failure keeps the editor open with its edits, and the caller's toast reports it.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: whether the editor closed.
//   - bool: whether the message was the editor's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *editor) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	switch msg := msg.(type) {
	case ask.ThemeSavedMsg:
		d.busy = false

		if msg.Err != nil {
			d.status = savedStatus(msg.Err)

			return nil, false, true
		}

		return nil, true, true
	default:
		// The editor has no other outcome.
		return nil, false, false
	}
}

// Release repaints the screen. It paints again in the theme it painted in before the editor opened,
// unless a save put another in use.
func (d *editor) Release() {
	d.deps.Paint()
}

// newDialog returns the editor of a theme, with the token list in focus and the cursor on the first
// token, and with Auto offered too for the Terminal theme's copy.
//
// Parameters:
//   - deps: the keeper, how its save runs, and how the screen repaints.
//   - from: the theme the editor starts from.
//   - taken: the themes whose IDs and names the theme must not take.
//   - title: New theme or Edit theme.
//   - id: the ID of the theme changed in place, or "" for a new theme.
//   - name: the text the Name field starts with.
//
// Returns:
//   - *editor: the editor.
func newDialog(deps editorDeps, from *theme.Theme, taken []*theme.Theme, title, id, name string) *editor {
	values := make(map[theme.Token]string, len(theme.Tokens()))

	for _, tok := range theme.Tokens() {
		values[tok] = from.Value(tok)
	}

	editor := &editor{
		deps:            deps,
		draft:           from,
		confirm:         nil,
		start:           maps.Clone(values),
		values:          values,
		status:          form.Status{Text: "", Tone: form.ToneNone},
		title:           title,
		id:              id,
		startName:       name,
		taken:           taken,
		modes:           []theme.Appearance{theme.Dark, theme.Light},
		name:            form.NewInput(name),
		hex:             form.Input{},
		focus:           form.Focus{At: listControl, Count: controls},
		cursor:          0,
		appearance:      from.Appearance,
		startAppearance: from.Appearance,
		gen:             0,
		busy:            false,
		discarded:       false,
	}

	if from.Appearance == theme.Auto {
		editor.modes = []theme.Appearance{theme.Auto, theme.Dark, theme.Light}
	}

	editor.redraft()
	editor.syncHex()

	return editor
}
