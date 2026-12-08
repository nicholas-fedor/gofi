// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themes

import (
	"context"
	"errors"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Loader reads the themes in the themes directory, such as one gofi theme import kept while the
// TUI runs. Its calls run outside the update loop.
type Loader interface {
	// LoadThemes reads the themes in the themes directory.
	LoadThemes(ctx context.Context) ([]*theme.Theme, error)
}

// Deps is what [Themes] starts with and reaches outside itself through.
type Deps struct {
	// Files reads the themes directory again for a pick whose theme the TUI does not know, or is
	// nil for a TUI that reads none.
	Files Loader
	// Store keeps the picks the Settings view and the first run keep.
	Store settings.Setter
	// Log receives the failures the themes log.
	Log *zerolog.Logger
	// Run turns work into a command that runs outside the update loop.
	Run ask.Run
	// Toasts is the stack the outcomes push their toasts onto.
	Toasts *toast.Stack
	// Draft returns the theme being edited in the theme editor, and reports whether the editor is
	// open.
	Draft func() (*theme.Theme, bool)
	// Settings returns the Settings view while it shows, or nil.
	Settings func() view.Settings
	// Beneath reports whether the first run's dialog shows.
	Beneath func() bool
	// Area returns the main panel of the window, which the Settings view fits.
	Area func() layout.Rect
	// Name is the ui.theme setting the TUI starts with.
	Name string
	// Mode is the ui.appearance setting the TUI starts with: auto, dark or light.
	Mode string
	// Themes are the themes to choose from.
	Themes []*theme.Theme
}

// Themes holds the themes the TUI paints with, the pick the screen shows, the pick stored in the
// settings and the styles of the theme in use.
type Themes struct {
	// log receives the failures the themes log.
	log *zerolog.Logger
	// run turns work into a command that runs outside the update loop.
	run ask.Run
	// files reads the themes directory again, or is nil.
	files Loader
	// store keeps the picks.
	store settings.Setter
	// toasts is the stack the outcomes push their toasts onto.
	toasts *toast.Stack
	// draft returns the theme being edited in the theme editor, and reports whether the editor is
	// open.
	draft func() (*theme.Theme, bool)
	// settings returns the Settings view while it shows, or nil.
	settings func() view.Settings
	// beneath reports whether the first run's dialog shows.
	beneath func() bool
	// area returns the main panel of the window.
	area func() layout.Rect
	// palette holds the styles of the current theme.
	palette style.Palette
	// held is the theme and appearance the settings hold, as their latest change reported them.
	held theme.Pick
	// name is the ui.theme value the screen shows.
	name string
	// mode is the ui.appearance value the screen shows.
	mode string
	// themes are the themes to choose from.
	themes []*theme.Theme
	// detected is the terminal appearance, used when ui.appearance is auto.
	detected theme.Appearance
}

// ReadMsg delivers the themes in the themes directory, read again for a pick whose theme the TUI
// did not know.
type ReadMsg struct {
	// err is why some themes did not load, or nil.
	err error
	// pick is the pick the themes were read for.
	pick theme.Pick
	// themes are the themes read.
	themes []*theme.Theme
}

// SettingsSavedMsg reports that a kept pick was written to the settings.
type SettingsSavedMsg struct {
	// Err is the failed write, or nil.
	Err error
}

// New returns the themes of a TUI that has not painted yet, on a dark terminal until the terminal
// says otherwise. It takes the pick it starts with as the one stored in the settings.
//
// Parameters:
//   - deps: the themes, the pick and what the themes reach outside themselves through.
//
// Returns:
//   - *Themes: the themes, which paint nothing until [Themes.Repaint].
func New(deps *Deps) *Themes {
	return &Themes{
		log: deps.Log, run: deps.Run, files: deps.Files, store: deps.Store, toasts: deps.Toasts,
		draft: deps.Draft, settings: deps.Settings, beneath: deps.Beneath, area: deps.Area,
		palette: style.Palette{}, held: theme.Pick{Name: deps.Name, Mode: deps.Mode},
		name: deps.Name, mode: deps.Mode, themes: deps.Themes, detected: theme.Dark,
	}
}

// Apply paints the TUI with a theme setting and an appearance at once, as the Settings view
// previews and keeps them.
//
// Parameters:
//   - name: the ui.theme value.
//   - mode: the ui.appearance value.
func (t *Themes) Apply(name, mode string) {
	t.name, t.mode = name, mode
	t.Repaint()
}

// Detected returns the terminal's appearance, which the auto appearance follows.
//
// Returns:
//   - theme.Appearance: dark until the terminal says otherwise.
func (t *Themes) Detected() theme.Appearance {
	return t.detected
}

// Held returns the theme and appearance the settings hold, as their latest change reported them.
//
// Returns:
//   - theme.Pick: the pick.
func (t *Themes) Held() theme.Pick {
	return t.held
}

// KeepPick keeps a pick in the settings, as the Settings view keeps the theme it previews.
//
// Parameters:
//   - pick: the theme and appearance.
//
// Returns:
//   - tea.Cmd: the writes, which deliver a [SettingsSavedMsg].
func (t *Themes) KeepPick(pick theme.Pick) tea.Cmd {
	store := t.store

	return t.run(func(ctx context.Context) tea.Msg {
		return SettingsSavedMsg{Err: savePick(ctx, store, pick)}
	})
}

// Kept returns the theme setting and appearance the screen shows.
//
// Returns:
//   - theme.Pick: the pick.
func (t *Themes) Kept() theme.Pick {
	return theme.Pick{Name: t.name, Mode: t.mode}
}

// List returns the themes to choose from.
//
// Returns:
//   - []*theme.Theme: the themes.
func (t *Themes) List() []*theme.Theme {
	return t.themes
}

// Palette returns the styles of the theme in use, which a repaint changes in place.
//
// Returns:
//   - *style.Palette: the styles.
func (t *Themes) Palette() *style.Palette {
	return &t.palette
}

// Repaint picks the theme for the setting and appearance. While the theme editor is open, the
// screen paints in the theme it edits instead.
func (t *Themes) Repaint() {
	if draft, ok := t.draft(); ok {
		t.palette = style.New(draft)

		return
	}

	appearance := t.detected

	switch t.mode {
	case theme.ModeDark:
		appearance = theme.Dark
	case theme.ModeLight:
		appearance = theme.Light
	default:
		// Auto follows the detected terminal appearance.
	}

	chosen, err := theme.Resolve(t.themes, t.name, appearance)
	if err != nil {
		t.log.Warn().Err(err).Msg("using the gofi theme")

		chosen, err = theme.Resolve(t.themes, theme.FallbackFamily, appearance)
		if err != nil {
			return
		}
	}

	t.palette = style.New(chosen)
}

// know adds the themes the TUI does not have yet, by ID, to the themes it paints with and to the
// Settings view's list while it shows.
//
// Parameters:
//   - read: the themes in the themes directory.
func (t *Themes) know(read []*theme.Theme) {
	var added []*theme.Theme

	for _, th := range read {
		known := slices.ContainsFunc(t.themes, func(have *theme.Theme) bool { return have.ID == th.ID })
		if !known {
			added = append(added, th)
		}
	}

	if len(added) == 0 {
		return
	}

	t.themes = append(slices.Clone(t.themes), added...)

	if shown := t.settings(); shown != nil {
		shown.Appearance().Offer(added)
		shown.Resize(t.area())
	}
}

// knows reports whether a ui.theme value names a theme or a family the TUI has.
//
// Parameters:
//   - name: the ui.theme value.
//
// Returns:
//   - bool: whether the value resolves to a theme.
func (t *Themes) knows(name string) bool {
	_, err := theme.Resolve(t.themes, name, theme.Dark)

	return err == nil
}

// read reads the themes directory again, outside the update loop, for a pick whose theme the TUI
// does not know.
//
// Parameters:
//   - pick: the pick stored in the settings.
//
// Returns:
//   - tea.Cmd: the read, which delivers a [ReadMsg].
func (t *Themes) read(pick theme.Pick) tea.Cmd {
	files := t.files

	return t.run(func(ctx context.Context) tea.Msg {
		read, err := files.LoadThemes(ctx)

		return ReadMsg{err: err, themes: read, pick: pick}
	})
}

// savePick writes a pick to the settings.
//
// Parameters:
//   - ctx: cancellation for the writes.
//   - store: the settings.
//   - pick: the pick.
//
// Returns:
//   - error: the failed writes, or nil.
func savePick(ctx context.Context, store settings.Setter, pick theme.Pick) error {
	themeErr := settings.Put(ctx, store, settings.Theme, pick.Name)
	modeErr := settings.Put(ctx, store, settings.Appearance, pick.Mode)

	err := errors.Join(themeErr, modeErr)
	if err != nil {
		return fmt.Errorf("keep theme: %w", err)
	}

	return nil
}
