// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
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
	folders []textField
	// resolver finds the theme a pick paints with.
	resolver themeResolver
	// count is how many audio files the folders hold.
	count folderCount
	// focus is the control in focus.
	focus focusRing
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

// libraryScannedMsg delivers the outcome of keeping the music folders and scanning them.
type libraryScannedMsg struct {
	// err is the failure, or nil.
	err error
}

// welcomeDismissedMsg delivers the outcome of recording the first run dismissed.
type welcomeDismissedMsg struct {
	// err is the failure, or nil.
	err error
}

// Controls of the Welcome dialog.
const (
	// welcomeFolder is a Music folders field.
	welcomeFolder welcomeControl = iota + 1
	// welcomeAddFolder is the add folder button.
	welcomeAddFolder
	// welcomeNavidrome is the Navidrome button.
	welcomeNavidrome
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
	// welcomeOpensNavidrome opens the Add Navidrome / Subsonic dialog over it.
	welcomeOpensNavidrome
	// welcomeOpensStation opens the Add station dialog over it.
	welcomeOpensStation
	// welcomeCloses closes it.
	welcomeCloses
)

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
		folders: []textField{newTextField(deps.folder)}, count: folderCount{files: 0, state: countNone},
		focus: focusRing{at: 0, count: 0}, gen: 0,
	}

	state.focus.count = len(state.controls())

	return state
}

// control returns the control in focus.
//
// Returns:
//   - welcomeControl: the control.
func (w *welcomeState) control() welcomeControl {
	controls := w.controls()

	return controls[min(max(w.focus.at, 0), len(controls)-1)]
}

// controls returns the controls in focus order: each folder, then add folder, the servers, the
// theme picker and appearances, Skip and Start.
//
// Returns:
//   - []welcomeControl: the controls.
func (w *welcomeState) controls() []welcomeControl {
	controls := slices.Repeat([]welcomeControl{welcomeFolder}, len(w.folders))

	return append(controls, welcomeAddFolder, welcomeNavidrome, welcomeRadio, welcomeTheme, welcomeAuto,
		welcomeDark, welcomeLight, welcomeSkip, welcomeStart)
}

// dismiss records in ui.first_run that the first run was dismissed, so it shows at no later
// start until the setting is reset.
//
// Returns:
//   - tea.Cmd: the write, which delivers a welcomeDismissedMsg, or nil without a store.
func (w *welcomeState) dismiss() tea.Cmd {
	if w.store == nil {
		return nil
	}

	store := w.store

	return w.run(func(ctx context.Context) tea.Msg {
		_, err := store.Set(ctx, firstRunSetting, []string{"false"})
		if err != nil {
			err = fmt.Errorf("set %s: %w", firstRunSetting, err)
		}

		return welcomeDismissedMsg{err: err}
	})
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
	if w.control() == welcomeTheme && (key == leftKey || key == rightKey) {
		w.cycleTheme(key)

		return nil
	}

	field := w.folder()
	if field != nil && !field.cursorKey(key) && field.edit(key, text) {
		return w.recount()
	}

	return nil
}

// folder returns the folder field in focus.
//
// Returns:
//   - *textField: the field, or nil while another control has focus.
func (w *welcomeState) folder() *textField {
	if w.focus.at < 0 || w.focus.at >= len(w.folders) {
		return nil
	}

	return &w.folders[w.focus.at]
}

// folderTexts returns the folders the fields hold, leaving out the empty ones.
//
// Returns:
//   - []string: the folders, in order.
func (w *welcomeState) folderTexts() []string {
	texts := make([]string, 0, len(w.folders))

	for i := range w.folders {
		if !w.folders[i].empty() {
			texts = append(texts, w.folders[i].text())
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
	case key == escKey:
		return w.skip(), welcomeCloses
	case key == enterKey:
		return w.press()
	case w.focus.move(key):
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

	field.insert(text)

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
	switch w.control() {
	case welcomeFolder:
		w.focus.next()
	case welcomeAddFolder:
		w.folders = append(w.folders, newTextField(""))
		w.focus = focusRing{at: len(w.folders) - 1, count: len(w.controls())}
	case welcomeNavidrome:
		return nil, welcomeOpensNavidrome
	case welcomeRadio:
		return nil, welcomeOpensStation
	case welcomeTheme:
		w.cycleTheme(rightKey)
	case welcomeAuto, welcomeDark, welcomeLight:
		w.repaint(themePick{name: w.pick.name, mode: appearanceOf(w.control())})
	case welcomeSkip:
		return w.skip(), welcomeCloses
	case welcomeStart:
		return w.start(), welcomeCloses
	default:
		// Every control is listed above.
	}

	return nil, welcomeStays
}

// skip closes the dialog keeping nothing it picked: the screen goes back to the theme it
// showed, and the count in flight stops. The first run shows no more.
//
// Returns:
//   - tea.Cmd: the command that records the first run dismissed, or nil without a store.
func (w *welcomeState) skip() tea.Cmd {
	w.stopCount()
	w.apply(w.kept.name, w.kept.mode)

	return w.dismiss()
}

// start keeps what the dialog picked: the folders, which are then scanned, and the theme. The
// count in flight stops, and the first run shows no more.
//
// Returns:
//   - tea.Cmd: the commands that keep the folders and scan them, delivering a
//     libraryScannedMsg, keep the theme, delivering a settingsSavedMsg, and record the first run
//     dismissed.
func (w *welcomeState) start() tea.Cmd {
	w.stopCount()

	folders, setup, store, pick := w.folderTexts(), w.setup, w.store, w.pick

	cmds := []tea.Cmd{w.dismiss()}

	if len(folders) > 0 {
		cmds = append(cmds, w.run(func(ctx context.Context) tea.Msg {
			err := setup.KeepFolders(ctx, folders)
			if err != nil {
				return libraryScannedMsg{err: err}
			}

			_, err = setup.Scan(ctx)

			return libraryScannedMsg{err: err}
		}))
	}

	if store != nil {
		cmds = append(cmds, w.run(func(ctx context.Context) tea.Msg {
			return settingsSavedMsg{err: savePick(ctx, store, pick)}
		}))
	}

	return tea.Batch(cmds...)
}
