// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Control is a control of the Welcome dialog that takes focus.
type Control int

// Action is what a key press or a click on the Welcome dialog asks of the caller.
type Action int

// Pick is a value of the ui.theme and ui.appearance settings.
type Pick struct {
	// Name is the ui.theme value: a theme family, such as gofi, or the ID of one theme.
	Name string
	// Mode is the ui.appearance value: auto, dark or light.
	Mode string
}

// Appearance is one choice of the appearance row: a ui.appearance value and how the row names
// it.
type Appearance struct {
	// Mode is the ui.appearance value, such as dark.
	Mode string
	// Label names it, such as Dark.
	Label string
}

// Deps is what the Welcome dialog counts, previews and keeps with outside itself.
type Deps struct {
	// Parent is the context the counts derive from.
	Parent context.Context //nolint:containedctx // The dialog's counts derive from the caller's lifetime.
	// Count counts the audio files a scan of folders would read. It runs outside the update loop.
	Count func(ctx context.Context, folders []string) (local.FileCount, error)
	// Apply paints the screen with a theme and an appearance.
	Apply func(name, mode string)
	// Resolve finds the theme a pick paints with.
	Resolve func(pick Pick) (*theme.Theme, bool)
	// Family returns the built-in family a theme is a variant of.
	Family func(id string) (theme.Family, bool)
	// Keep keeps folders as the music folders and scans them.
	Keep func(folders []string) tea.Cmd
	// KeepTheme keeps a pick in the settings, or is nil to keep it for the session only.
	KeepTheme func(pick Pick) tea.Cmd
	// Dismiss records that the first run was dismissed, or is nil to dismiss it for the session
	// only.
	Dismiss func() tea.Cmd
	// Folder is the folder the first field holds, such as ~/Music, or "".
	Folder string
	// Kept is the theme the screen shows, which Skip puts back.
	Kept Pick
	// Appearances are the choices of the appearance row, Auto, Dark and Light in that order.
	Appearances []Appearance
}

// Dialog is the Welcome dialog of the first run: the music folders and how many audio files they
// hold, the servers to add, and the theme.
//
// A Dialog holds no lock, so only the update loop may use it. Its counts run outside the loop
// and hand their outcome back as messages for Land.
type Dialog struct {
	// deps counts, previews and keeps.
	deps Deps
	// cancel stops the count in flight, or is nil.
	cancel context.CancelFunc
	// kept is the theme the screen showed when the dialog opened, which Skip puts back.
	kept Pick
	// pick is the theme picked.
	pick Pick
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

// What a key press or a click on the Welcome dialog asks of the caller.
const (
	// Stays asks nothing.
	Stays Action = iota
	// OpensJellyfin asks for the Add Jellyfin dialog over it.
	OpensJellyfin
	// OpensNavidrome asks for the Add Navidrome / Subsonic dialog over it.
	OpensNavidrome
	// OpensPlex asks for the Link Plex dialog over it.
	OpensPlex
	// OpensStation asks for the Add station dialog over it.
	OpensStation
	// Closes asks the caller to close it.
	Closes
)

// The Welcome dialog names its blank rows, so a short area leaves those out first.
var _ dialog.GapLister = (*Dialog)(nil)

// New returns the Welcome dialog with the focus on the first folder, which holds the folder deps
// names, and the kept theme picked.
//
// Parameters:
//   - deps: the folder, the theme, and what counts, previews and keeps.
//
// Returns:
//   - *Dialog: the dialog.
func New(deps *Deps) *Dialog {
	opened := &Dialog{
		deps: *deps, cancel: nil, kept: deps.Kept, pick: deps.Kept, folders: []form.Input{form.NewInput(deps.Folder)},
		count: folderCount{files: 0, state: countNone}, focus: form.Focus{At: 0, Count: 0}, gen: 0,
	}

	opened.focus.Count = len(opened.controls())

	return opened
}

// Focused returns the control in focus.
//
// Returns:
//   - Control: the control.
func (d *Dialog) Focused() Control {
	controls := d.controls()

	return controls[min(max(d.focus.At, 0), len(controls)-1)]
}

// Stored takes the pick the settings hold after a change made elsewhere, such as through gofi
// config set, as the one Skip puts back.
//
// Parameters:
//   - pick: the pick the settings hold.
func (d *Dialog) Stored(pick Pick) {
	d.kept = pick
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
