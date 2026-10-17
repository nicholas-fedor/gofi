// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// welcomeControl is a control of the Welcome dialog that takes focus.
type welcomeControl int

// welcomeAction is what a key press on the Welcome dialog asks of the model.
type welcomeAction int

// welcomeState is the Welcome dialog of the first run, which shows in place of the open tab
// when gofi has no music folders and no servers: the music folders and how many audio files
// they hold, the servers to add, and the theme.
//
// A welcomeState holds no lock, so only the update loop may use it. Its calls run outside the
// loop and hand their outcome back as messages for land.
type welcomeState struct {
	// parent is the context the counts derive from.
	parent context.Context //nolint:containedctx // Each count stops on its own when the folders change.
	// setup counts and keeps the folders.
	setup LibrarySetup
	// store keeps the theme, or is nil to keep it for the session only.
	store settingSetter
	// apply paints the screen with a pick.
	apply func(name, mode string)
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// cancel stops the count in flight, or is nil.
	cancel context.CancelFunc
	// kept is the theme the screen showed when the dialog opened, which Skip puts back.
	kept themePick
	// pick is the theme picked.
	pick themePick
	// folders are the Music folders fields.
	folders []form.Input
	// resolver finds the theme a pick paints with.
	resolver themeResolver
	// count is how many audio files the folders hold.
	count folderCount
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the counts, so the outcome of one the folders changed since is dropped.
	gen uint64
}

// welcomeDeps is what [newWelcome] builds the dialog from.
type welcomeDeps struct {
	// parent is the context the counts derive from.
	parent context.Context //nolint:containedctx // The dialog's counts derive from the model's lifetime.
	// setup counts and keeps the folders.
	setup LibrarySetup
	// store keeps the theme, or is nil.
	store settingSetter
	// apply paints the screen with a pick.
	apply func(name, mode string)
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// folder is the folder the first field holds, such as ~/Music, or "".
	folder string
	// kept is the theme the screen shows.
	kept themePick
	// themes are the themes to choose from.
	themes []*theme.Theme
	// detected is the terminal's appearance.
	detected theme.Appearance
}

// Controls of the Welcome dialog.
const (
	// welcomeFolder is a Music folders field.
	welcomeFolder welcomeControl = iota + 1
	// welcomeAddFolder is the add folder button.
	welcomeAddFolder
	// welcomeJellyfin is the Jellyfin button.
	welcomeJellyfin
	// welcomeNavidrome is the Navidrome button.
	welcomeNavidrome
	// welcomePlex is the Plex button.
	welcomePlex
	// welcomeRadio is the Radio button.
	welcomeRadio
	// welcomeTheme is the theme picker.
	welcomeTheme
	// welcomeAuto is the Auto appearance.
	welcomeAuto
	// welcomeDark is the Dark appearance.
	welcomeDark
	// welcomeLight is the Light appearance.
	welcomeLight
	// welcomeSkip is the Skip button.
	welcomeSkip
	// welcomeStart is the Start button.
	welcomeStart
)

// What a key press on the Welcome dialog asks of the model.
const (
	// welcomeStays asks nothing.
	welcomeStays welcomeAction = iota
	// welcomeOpensJellyfin opens the Add Jellyfin dialog over it.
	welcomeOpensJellyfin
	// welcomeOpensNavidrome opens the Add Navidrome / Subsonic dialog over it.
	welcomeOpensNavidrome
	// welcomeOpensPlex opens the Link Plex dialog over it.
	welcomeOpensPlex
	// welcomeOpensStation opens the Add station dialog over it.
	welcomeOpensStation
	// welcomeCloses closes it.
	welcomeCloses
)

// The Welcome dialog names its blank rows, so a short area leaves those out first.
var _ dialog.GapLister = (*welcomeState)(nil)

// newWelcome returns the Welcome dialog with the focus on the first folder, which holds folder,
// and the kept theme picked.
//
// Parameters:
//   - deps: the folder, the theme, the setup and how to run its calls.
//
// Returns:
//   - *welcomeState: the dialog.
func newWelcome(deps *welcomeDeps) *welcomeState {
	state := &welcomeState{
		parent: deps.parent, setup: deps.setup, store: deps.store, apply: deps.apply, run: deps.run, cancel: nil,
		resolver: themeResolver{themes: deps.themes, detected: deps.detected}, kept: deps.kept, pick: deps.kept,
		folders: []form.Input{form.NewInput(deps.folder)}, count: folderCount{files: 0, state: countNone},
		focus: form.Focus{At: 0, Count: 0}, gen: 0,
	}

	state.focus.Count = len(state.controls())

	return state
}

// control returns the control in focus.
//
// Returns:
//   - welcomeControl: the control.
func (w *welcomeState) control() welcomeControl {
	controls := w.controls()

	return controls[min(max(w.focus.At, 0), len(controls)-1)]
}

// controls returns the controls in focus order: each folder, then add folder, the servers, the
// theme picker and appearances, Skip and Start.
//
// Returns:
//   - []welcomeControl: the controls.
func (w *welcomeState) controls() []welcomeControl {
	controls := slices.Repeat([]welcomeControl{welcomeFolder}, len(w.folders))

	return append(controls, welcomeAddFolder, welcomeJellyfin, welcomeNavidrome, welcomePlex, welcomeRadio,
		welcomeTheme, welcomeAuto, welcomeDark, welcomeLight, welcomeSkip, welcomeStart)
}

// edit hands a key press that moves no focus to the control in focus: the left and right
// arrows pick the theme before or after on the theme picker, and a folder field takes the key,
// counting the folders again when it changes.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the pause before the count, or nil.
func (w *welcomeState) edit(key, text string) tea.Cmd {
	if w.control() == welcomeTheme && (key == keymap.Left || key == keymap.Right) {
		w.cycleTheme(key)

		return nil
	}

	field := w.folder()
	if field != nil && !field.CursorKey(key) && field.Edit(key, text) {
		return w.recount()
	}

	return nil
}

// folder returns the folder field in focus.
//
// Returns:
//   - *form.Input: the field, or nil while another control has focus.
func (w *welcomeState) folder() *form.Input {
	if w.focus.At < 0 || w.focus.At >= len(w.folders) {
		return nil
	}

	return &w.folders[w.focus.At]
}

// folderTexts returns the folders the fields hold, leaving out the empty ones.
//
// Returns:
//   - []string: the folders, in order.
func (w *welcomeState) folderTexts() []string {
	texts := make([]string, 0, len(w.folders))

	for i := range w.folders {
		if !w.folders[i].Empty() {
			texts = append(texts, w.folders[i].Text())
		}
	}

	return texts
}

// key handles a key press: tab, shift+tab and the up and down arrows move the focus, enter
// presses the control in focus, and esc skips, as Skip does. The left and right arrows pick
// the theme before or after on the theme picker. Every other key edits the folder in focus,
// and a folder that changes is counted again.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - welcomeAction: what the key asks of the model.
func (w *welcomeState) key(key, text string) (tea.Cmd, welcomeAction) {
	switch {
	case key == keymap.Esc:
		return w.skip(), welcomeCloses
	case key == keymap.Enter:
		return w.press()
	case w.focus.Move(key):
		return nil, welcomeStays
	default:
		return w.edit(key, text), welcomeStays
	}
}

// land takes in the outcome of a count, or the debounce before one.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the count the debounce starts, or nil.
//   - bool: whether the message was the dialog's.
func (w *welcomeState) land(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case countTickMsg:
		if msg.gen != w.gen {
			return nil, true
		}

		return w.countNow(), true
	case filesCountedMsg:
		w.landCount(&msg)

		return nil, true
	default:
		return nil, false
	}
}

// paste puts pasted text into the folder in focus, and counts the folders again.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: the debounce before the count, or nil.
func (w *welcomeState) paste(text string) tea.Cmd {
	field := w.folder()
	if field == nil {
		return nil
	}

	field.Insert(text)

	return w.recount()
}

// press presses the control in focus: enter in a folder moves to the next control, add folder
// adds an empty folder below the last and focuses it, the theme picker picks the next theme,
// an appearance picks itself, and the server, Skip and Start buttons ask the model for their
// dialog or to close.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - welcomeAction: what the press asks of the model.
func (w *welcomeState) press() (tea.Cmd, welcomeAction) {
	control := w.control()

	action, ok := serverDialog(control)
	if ok {
		return nil, action
	}

	switch control {
	case welcomeFolder:
		w.focus.Next()
	case welcomeAddFolder:
		w.folders = append(w.folders, form.NewInput(""))
		w.focus = form.Focus{At: len(w.folders) - 1, Count: len(w.controls())}
	case welcomeTheme:
		w.cycleTheme(keymap.Right)
	case welcomeAuto, welcomeDark, welcomeLight:
		w.repaint(themePick{name: w.pick.name, mode: appearanceOf(w.control())})
	case welcomeSkip:
		return w.skip(), welcomeCloses
	case welcomeStart:
		return w.start(), welcomeCloses
	default:
		// The server buttons open their dialogs above.
	}

	return nil, welcomeStays
}

// serverDialog returns the dialog a server button of the first run asks the model for.
//
// Parameters:
//   - control: the control.
//
// Returns:
//   - welcomeAction: the dialog to open, or welcomeStays for a control that is no server button.
//   - bool: whether the control is a server button.
func serverDialog(control welcomeControl) (welcomeAction, bool) {
	switch control {
	case welcomeJellyfin:
		return welcomeOpensJellyfin, true
	case welcomeNavidrome:
		return welcomeOpensNavidrome, true
	case welcomePlex:
		return welcomeOpensPlex, true
	case welcomeRadio:
		return welcomeOpensStation, true
	default:
		return welcomeStays, false
	}
}
