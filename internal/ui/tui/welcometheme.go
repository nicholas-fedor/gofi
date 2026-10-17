// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// cycleTheme picks the theme family after the picked one for right, or the one before for
// left, round the list of families, and paints the screen with it.
//
// Parameters:
//   - key: the arrow.
func (w *welcomeState) cycleTheme(key string) {
	families := theme.Families()
	at := slices.IndexFunc(families, func(family theme.Family) bool { return family.ID == w.pick.name })

	if chosen, ok := w.resolver.resolve(w.pick); ok && at < 0 {
		family, found := familyOf(chosen.ID)

		at = slices.IndexFunc(families, func(each theme.Family) bool { return found && each.ID == family.ID })
	}

	step := 1
	if key == keymap.Left {
		step = -1
	}

	at = ((max(at, 0)+step)%len(families) + len(families)) % len(families)
	w.repaint(themePick{name: families[at].ID, mode: w.pick.mode})
}

// repaint picks a theme and paints the screen with it at once, as the Settings view previews.
//
// Parameters:
//   - pick: the theme and appearance.
func (w *welcomeState) repaint(pick themePick) {
	w.pick = pick
	w.apply(pick.name, pick.mode)
}

// appearanceOf returns the appearance setting an appearance control picks.
//
// Parameters:
//   - control: the control.
//
// Returns:
//   - string: auto, dark or light.
func appearanceOf(control welcomeControl) string {
	switch control {
	case welcomeDark:
		return appearanceDark
	case welcomeLight:
		return appearanceLight
	case welcomeFolder, welcomeAddFolder, welcomeJellyfin, welcomeNavidrome, welcomePlex, welcomeRadio, welcomeTheme,
		welcomeAuto, welcomeSkip,
		welcomeStart:
		return appearanceAuto
	default:
		return appearanceAuto
	}
}
