// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Control is a control of the Welcome dialog that takes focus.
type Control int

// appearance is one choice of the appearance row: a ui.appearance value and how the row names
// it.
type appearance struct {
	// mode is the ui.appearance value, such as dark.
	mode string
	// label names it, such as Dark.
	label string
}

// Setup keeps the music folders the first run picks, which it counts and scans. Its calls run
// outside the update loop.
type Setup interface {
	// CountFiles counts the audio files a scan of folders would read.
	CountFiles(ctx context.Context, folders []string) (source.FileCount, error)
	// KeepFolders records folders as the music folders.
	KeepFolders(ctx context.Context, folders []string) error
	// Scan indexes the music folders.
	Scan(ctx context.Context) (source.ScanResult, error)
}

// Setter writes a setting, such as ui.first_run once the first run is dismissed.
type Setter interface {
	// Set validates args for key and stores the result.
	Set(ctx context.Context, key string, args []string) (settings.Value, error)
}

// Deps is what the Welcome dialog counts, previews and keeps with outside itself.
type Deps struct {
	// Setup counts, keeps and scans the music folders. Without one, no first run shows.
	Setup Setup
	// Settings records that the first run was dismissed, or is nil to dismiss it for the session
	// only.
	Settings Setter
	// Apply paints the screen with a theme and an appearance.
	Apply func(name, mode string)
	// Resolve finds the theme a pick paints with.
	Resolve func(pick theme.Pick) (*theme.Theme, bool)
	// KeepTheme keeps a pick in the settings, or is nil to keep it for the session only.
	KeepTheme func(pick theme.Pick) tea.Cmd
	// Kept returns the pick the settings hold, which the dialog opens on and Skip puts back.
	Kept func() theme.Pick
	// Folder is the folder the first field holds, such as ~/Music, or "".
	Folder string
}

// Dialog is the Welcome dialog of the first run: the music folders and how many audio files they
// hold, the servers to add, and the theme.
//
// A Dialog holds no lock, so only the update loop may use it. Its counts run outside the loop
// and hand their outcome back as messages for Land.
type Dialog struct {
	// rt is the runtime the dialog's counts and writes run under.
	rt *view.Runtime
	// deps counts, previews and keeps.
	deps Deps
	// cancel stops the count in flight, or is nil.
	cancel context.CancelFunc
	// appearances are the choices of the appearance row, Auto, Dark and Light in that order.
	appearances []appearance
	// pick is the theme picked.
	pick theme.Pick
	// folders are the Music folders fields.
	folders []form.Input
	// count is how many audio files the folders hold.
	count folderCount
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the counts, so the outcome of one the folders changed since is dropped.
	gen uint64
}

// Controls of the Welcome dialog.
const (
	// Folder is a Music folders field.
	Folder Control = iota + 1
	// AddFolder is the add folder button.
	AddFolder
	// Jellyfin is the Jellyfin button.
	Jellyfin
	// Navidrome is the Navidrome button.
	Navidrome
	// Plex is the Plex button.
	Plex
	// Radio is the Radio button.
	Radio
	// Theme is the theme picker.
	Theme
	// Auto is the Auto appearance.
	Auto
	// Dark is the Dark appearance.
	Dark
	// Light is the Light appearance.
	Light
	// Skip is the Skip button.
	Skip
	// Start is the Start button.
	Start
)

// The Welcome dialog is a dialog that names its blank rows, so a short area leaves those out first.
var (
	_ dialog.Dialog = (*Dialog)(nil)
	_ box.GapLister = (*Dialog)(nil)
)

// New returns the Welcome dialog with the focus on the first folder and the theme the settings
// hold picked. The first folder holds the folder deps names.
//
// Parameters:
//   - rt: the runtime the counts derive from and the writes run under.
//   - deps: the folders' setup, the theme, and what previews and keeps.
//
// Returns:
//   - *Dialog: the dialog.
func New(rt *view.Runtime, deps *Deps) *Dialog {
	opened := &Dialog{
		rt: rt, deps: *deps, cancel: nil, appearances: appearances(), pick: deps.Kept(),
		folders: []form.Input{form.NewInput(deps.Folder)}, count: folderCount{files: 0, state: countNone},
		focus: form.Focus{At: 0, Count: 0}, gen: 0,
	}

	opened.focus.Count = len(opened.controls())

	return opened
}

// Beneath marks the Welcome dialog as one that shows in place of the open tab, beneath the other
// dialogs, which open over it and close back to it. Its controls mark [dialog.BeneathZone] zones.
func (*Dialog) Beneath() {}

// Focused returns the control in focus.
//
// Returns:
//   - Control: the control.
func (d *Dialog) Focused() Control {
	controls := d.controls()

	return controls[min(max(d.focus.At, 0), len(controls)-1)]
}

// Release stops the count in flight, if any.
func (d *Dialog) Release() {
	d.stopCount()
}

// controls returns the controls in focus order: each folder, then add folder, the servers, the
// theme picker and appearances, Skip and Start.
//
// Returns:
//   - []Control: the controls.
func (d *Dialog) controls() []Control {
	controls := slices.Repeat([]Control{Folder}, len(d.folders))

	return append(controls, AddFolder, Jellyfin, Navidrome, Plex, Radio, Theme, Auto, Dark, Light, Skip, Start)
}

// folder returns the folder field in focus.
//
// Returns:
//   - *form.Input: the field, or nil while another control has focus.
func (d *Dialog) folder() *form.Input {
	if d.focus.At < 0 || d.focus.At >= len(d.folders) {
		return nil
	}

	return &d.folders[d.focus.At]
}

// folderTexts returns the folders the fields hold, leaving out the empty ones.
//
// Returns:
//   - []string: the folders, in order.
func (d *Dialog) folderTexts() []string {
	texts := make([]string, 0, len(d.folders))

	for i := range d.folders {
		if !d.folders[i].Empty() {
			texts = append(texts, d.folders[i].Text())
		}
	}

	return texts
}

// appearances returns the choices of the appearance row, as the Settings view's appearance choice
// names them.
//
// Returns:
//   - []appearance: Auto, Dark and Light.
func appearances() []appearance {
	modes := theme.Modes()
	choices := make([]appearance, 0, len(modes))

	for _, mode := range modes {
		choices = append(choices, appearance{mode: mode, label: caption.AppearanceLabel(mode)})
	}

	return choices
}
