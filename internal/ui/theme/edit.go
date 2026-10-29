// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
)

// Slug returns the ID a theme name gives, as [Import] makes it. The ID is the name in lower-case
// ASCII, with each accented Latin letter spelled without its accent and dashes for what is not a
// letter or a digit.
//
// Parameters:
//   - name: the name, such as gofi Dark copy.
//
// Returns:
//   - string: the ID, such as gofi-dark-copy, or "theme" for a name that gives none.
func Slug(name string) string {
	return idOf(name)
}

// Taken reports whether a theme of themes, a family or the Terminal theme has id. It also
// reports whether a theme of themes or a family has name in any case. [Import] tells a taken ID
// or name the same way.
//
// Parameters:
//   - themes: the themes there are.
//   - id: the ID.
//   - name: the name.
//
// Returns:
//   - bool: whether the ID or the name is taken.
func Taken(themes []*Theme, id, name string) bool {
	ids, names := takenSets(themes)

	return slices.Contains(ids, id) || slices.Contains(names, strings.ToLower(name))
}

// IsBuiltin reports whether id names a built-in theme, which gofi never writes over.
//
// Parameters:
//   - id: the theme ID.
//
// Returns:
//   - bool: whether a built-in theme has the ID.
func IsBuiltin(id string) bool {
	if id == TerminalID {
		return true
	}

	names, err := fs.Glob(builtinFiles, "builtin/*.toml")
	if err != nil {
		return false
	}

	return slices.ContainsFunc(names, func(name string) bool {
		// Files are named NN-id.toml, as Builtin reads them.
		_, builtin, _ := strings.Cut(strings.TrimSuffix(path.Base(name), themeExt), "-")

		return builtin == id
	})
}

// Value returns the color of tok as a theme file gives it.
//
// Parameters:
//   - tok: the token.
//
// Returns:
//   - string: "#RRGGBB", the name of an ANSI color, such as "cyan", or "default".
func (t *Theme) Value(tok Token) string {
	return formatColor(t.colors[tok])
}

// Shortfall describes a pair of the contrast policy as t falls short on it, such as "accent on
// bg 1.8 < 4.5:1". The ratio is cut to one decimal, so a pair that falls short never reads as
// passing.
//
// Parameters:
//   - t: the theme.
//   - rule: the pair.
//
// Returns:
//   - string: the pair, its ratio and its least ratio, or the pair alone when a color of it is
//     one the terminal sets.
func Shortfall(t *Theme, rule Rule) string {
	pair := string(rule.FG) + " on " + string(rule.BG)

	ratio, ok := t.ratio(rule)
	if !ok {
		return pair
	}

	return fmt.Sprintf("%s %.1f < %s:1", pair, floorTenth(ratio), strconv.FormatFloat(rule.Min, 'f', -1, 64))
}

// takenSets returns the IDs and the names that a new theme must not take. The IDs are those of
// themes, of the families and of the Terminal theme. The names are those of themes and of the
// families, in lower case.
//
// Parameters:
//   - themes: the themes there are.
//
// Returns:
//   - ids: the IDs.
//   - names: the names, in lower case.
//
//nolint:nonamedreturns // Same-type returns need names.
func takenSets(themes []*Theme) (ids, names []string) {
	ids = make([]string, 0, len(themes)+len(Families())+1)
	names = make([]string, 0, len(themes)+len(Families()))

	ids = append(ids, TerminalID)

	for _, th := range themes {
		ids, names = append(ids, th.ID), append(names, strings.ToLower(th.Name))
	}

	for _, family := range Families() {
		ids, names = append(ids, family.ID), append(names, strings.ToLower(family.Name))
	}

	return ids, names
}
