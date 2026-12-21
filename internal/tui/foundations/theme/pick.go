// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import "slices"

// Pick is a value of the ui.theme and ui.appearance settings, which together name the theme gofi
// paints with.
type Pick struct {
	// Name is the ui.theme value, which is a theme family, such as gofi, or the ID of one theme.
	Name string
	// Mode is the ui.appearance value, which is [ModeAuto], [ModeDark], or [ModeLight].
	Mode string
}

// Resolver finds the theme a pick paints with, among the themes there are and given the terminal's
// appearance.
type Resolver struct {
	// Themes are the themes to choose from.
	Themes []*Theme
	// Detected is the terminal's appearance, which [ModeAuto] follows.
	Detected Appearance
}

// The ui.appearance values, and the family a pick paints with when no theme is found for it.
const (
	// ModeAuto follows the terminal background.
	ModeAuto = "auto"
	// ModeDark uses the dark variant of a theme family.
	ModeDark = "dark"
	// ModeLight uses the light variant of a theme family.
	ModeLight = "light"
	// FallbackFamily is the family a pick paints with when no theme is found for it.
	FallbackFamily = "gofi"
)

// Modes returns the ui.appearance values in the order an appearance choice shows them.
//
// Returns:
//   - []string: auto, dark, and light.
func Modes() []string {
	return []string{ModeAuto, ModeDark, ModeLight}
}

// FamilyOf returns the built-in family a theme is a variant of.
//
// Parameters:
//   - id: the theme's ID.
//
// Returns:
//   - Family: the family.
//   - bool: false when the theme is in no family.
func FamilyOf(id string) (Family, bool) {
	for _, family := range Families() {
		if family.Dark == id || family.Light == id {
			return family, true
		}
	}

	return Family{ID: "", Name: "", Dark: "", Light: ""}, false
}

// With returns a copy of the themes with one theme put in place of the theme that has its ID, or
// at the end when none has it.
//
// Parameters:
//   - themes: the themes.
//   - th: the theme.
//
// Returns:
//   - []*Theme: the copy.
func With(themes []*Theme, th *Theme) []*Theme {
	out := slices.Clone(themes)

	at := slices.IndexFunc(out, func(have *Theme) bool { return have.ID == th.ID })
	if at < 0 {
		return append(out, th)
	}

	out[at] = th

	return out
}

// PickFor returns the pick that paints with a theme, given the appearance chosen with the
// appearance choice.
//
// A variant of a family is picked by the family, which leaves the choice between its variants to
// the appearance. The pick is under the chosen appearance when the family paints with the variant
// under it, or else under the appearance of the variant's slot in the family.
//
// Picking the family also keeps a dark variant whose ID is the family's own, such as Tokyo Night,
// from painting as its light variant.
//
// Any other theme is picked by its ID under the chosen appearance.
//
// Parameters:
//   - chosen: the theme.
//   - mode: the chosen ui.appearance value.
//
// Returns:
//   - Pick: the pick, which paints with chosen.
func (r *Resolver) PickFor(chosen *Theme, mode string) Pick {
	family, ok := FamilyOf(chosen.ID)
	if !ok {
		return Pick{Name: chosen.ID, Mode: mode}
	}

	resolved, err := Resolve(r.Themes, family.ID, r.effective(mode))
	if err == nil && resolved == chosen {
		return Pick{Name: family.ID, Mode: mode}
	}

	if family.Light == chosen.ID {
		return Pick{Name: family.ID, Mode: ModeLight}
	}

	return Pick{Name: family.ID, Mode: ModeDark}
}

// Resolve returns the theme a pick paints with. A pick that no theme is found for paints with
// [FallbackFamily].
//
// Parameters:
//   - pick: the pick.
//
// Returns:
//   - *Theme: the theme.
//   - bool: false when not even [FallbackFamily] has a theme.
func (r *Resolver) Resolve(pick Pick) (*Theme, bool) {
	appearance := r.effective(pick.Mode)

	chosen, err := Resolve(r.Themes, pick.Name, appearance)
	if err == nil {
		return chosen, true
	}

	chosen, err = Resolve(r.Themes, FallbackFamily, appearance)

	return chosen, err == nil
}

// effective returns the appearance a ui.appearance value paints with.
//
// Parameters:
//   - mode: the ui.appearance value.
//
// Returns:
//   - Appearance: dark or light, or the terminal's appearance for auto.
func (r *Resolver) effective(mode string) Appearance {
	switch mode {
	case ModeDark:
		return Dark
	case ModeLight:
		return Light
	default:
		return r.Detected
	}
}
