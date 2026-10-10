// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// settingSetter stores one setting, as [settings.Settings] does.
type settingSetter interface {
	// Set validates args for key and stores the result.
	Set(ctx context.Context, key string, args []string) (settings.Value, error)
}

// themePick is a value of the ui.theme and ui.appearance settings.
type themePick struct {
	// name is the ui.theme value: a theme family, such as gofi, or the ID of one theme.
	name string
	// mode is the ui.appearance value: auto, dark or light.
	mode string
}

// themeResolver finds the theme a pick paints with, as the parent's repaint does.
type themeResolver struct {
	// themes are the themes to choose from.
	themes []*theme.Theme
	// detected is the terminal's appearance, which auto follows.
	detected theme.Appearance
}

// settingsSavedMsg reports that a kept pick was written to the settings.
type settingsSavedMsg struct {
	// err is the failed write, or nil.
	err error
}

// Settings a pick holds, and the ui.appearance values.
const (
	// themeSetting is the key of the theme setting.
	themeSetting = "ui.theme"
	// appearanceSetting is the key of the appearance setting.
	appearanceSetting = "ui.appearance"
	// appearanceAuto follows the terminal background.
	appearanceAuto = "auto"
	// appearanceDark uses the dark variant of a theme family.
	appearanceDark = "dark"
	// appearanceLight uses the light variant of a theme family.
	appearanceLight = "light"
)

// The settings store must satisfy the view's setter.
var _ settingSetter = (*settings.Settings)(nil)

// effective returns the appearance a ui.appearance value paints with.
//
// Parameters:
//   - mode: the ui.appearance value.
//
// Returns:
//   - theme.Appearance: dark or light, or the terminal's appearance for auto.
func (r *themeResolver) effective(mode string) theme.Appearance {
	switch mode {
	case appearanceDark:
		return theme.Dark
	case appearanceLight:
		return theme.Light
	default:
		return r.detected
	}
}

// pickFor returns the pick that paints with a theme, given the appearance chosen with the
// appearance choice. A variant of a family is picked by the family, so the appearance keeps
// choosing between its variants: under the chosen appearance when the family paints with the
// variant under it, or else under the appearance of the variant's slot in the family. Picking
// the family also keeps a dark variant whose ID is the family's own, such as Tokyo Night, from
// painting as its light variant. Any other theme is picked by its ID under the chosen
// appearance.
//
// Parameters:
//   - chosen: the theme.
//   - mode: the chosen ui.appearance value.
//
// Returns:
//   - themePick: the pick, which paints with chosen.
func (r *themeResolver) pickFor(chosen *theme.Theme, mode string) themePick {
	family, ok := familyOf(chosen.ID)
	if !ok {
		return themePick{name: chosen.ID, mode: mode}
	}

	resolved, err := theme.Resolve(r.themes, family.ID, r.effective(mode))
	if err == nil && resolved == chosen {
		return themePick{name: family.ID, mode: mode}
	}

	if family.Light == chosen.ID {
		return themePick{name: family.ID, mode: appearanceLight}
	}

	return themePick{name: family.ID, mode: appearanceDark}
}

// resolve returns the theme a pick paints with. A pick that names no theme paints with the gofi
// family.
//
// Parameters:
//   - pick: the pick.
//
// Returns:
//   - *theme.Theme: the theme.
//   - bool: false when not even the gofi family has a theme.
func (r *themeResolver) resolve(pick themePick) (*theme.Theme, bool) {
	appearance := r.effective(pick.mode)

	chosen, err := theme.Resolve(r.themes, pick.name, appearance)
	if err == nil {
		return chosen, true
	}

	chosen, err = theme.Resolve(r.themes, fallbackTheme, appearance)

	return chosen, err == nil
}

// appearanceModes returns the ui.appearance values in the order the choice shows them.
//
// Returns:
//   - []string: auto, dark and light.
func appearanceModes() []string {
	return []string{appearanceAuto, appearanceDark, appearanceLight}
}

// familyOf returns the built-in family a theme is a variant of.
//
// Parameters:
//   - id: the theme's ID.
//
// Returns:
//   - theme.Family: the family.
//   - bool: false when the theme is in no family.
func familyOf(id string) (theme.Family, bool) {
	for _, family := range theme.Families() {
		if family.Dark == id || family.Light == id {
			return family, true
		}
	}

	return theme.Family{ID: "", Name: "", Dark: "", Light: ""}, false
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
func savePick(ctx context.Context, store settingSetter, pick themePick) error {
	_, themeErr := store.Set(ctx, themeSetting, []string{pick.name})
	_, modeErr := store.Set(ctx, appearanceSetting, []string{pick.mode})

	err := errors.Join(themeErr, modeErr)
	if err != nil {
		return fmt.Errorf("keep theme: %w", err)
	}

	return nil
}
