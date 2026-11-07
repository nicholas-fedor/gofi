// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// appearanceOf returns the ui.appearance value an appearance control picks.
//
// Parameters:
//   - control: Auto, Dark or Light.
//
// Returns:
//   - string: the value, or the picked one for a control the appearance row does not hold.
func (d *Dialog) appearanceOf(control Control) string {
	at := int(control - Auto)
	if at < 0 || at >= len(d.appearances) {
		return d.pick.Mode
	}

	return d.appearances[at].mode
}

// cycleTheme picks the theme family after the picked one for right, or the one before for left.
// It goes round the list of families and paints the screen with the family picked.
//
// Parameters:
//   - key: the arrow.
func (d *Dialog) cycleTheme(key string) {
	families := theme.Families()
	at := slices.IndexFunc(families, func(family theme.Family) bool { return family.ID == d.pick.Name })

	if chosen, ok := d.deps.Resolve(d.pick); ok && at < 0 {
		family, found := theme.FamilyOf(chosen.ID)

		at = slices.IndexFunc(families, func(each theme.Family) bool { return found && each.ID == family.ID })
	}

	step := 1
	if key == keymap.Left {
		step = -1
	}

	at = ((max(at, 0)+step)%len(families) + len(families)) % len(families)
	d.repaint(theme.Pick{Name: families[at].ID, Mode: d.pick.Mode})
}

// repaint picks a theme and paints the screen with it at once, as the Settings view previews.
//
// Parameters:
//   - pick: the theme and appearance.
func (d *Dialog) repaint(pick theme.Pick) {
	d.pick = pick
	d.deps.Apply(pick.Name, pick.Mode)
}
