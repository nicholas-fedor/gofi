// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// Family groups a theme's dark and light variants under one name.
type Family struct {
	// ID is the name used in the ui.theme setting.
	ID string
	// Name is the display name.
	Name string
	// Dark is the theme used with a dark background.
	Dark string
	// Light is the theme used with a light background, or "" when the family has none.
	Light string
}

// The directory is embedded rather than builtin/*.toml, so the package still compiles for the
// generator when no themes have been generated.
//
//go:embed builtin
var builtinFiles embed.FS

// Builtin returns the built-in themes in design order, as the Settings › Appearance board lists
// them. That is the themes generated from the design tokens, with the Terminal theme after gofi
// Light.
//
// Returns:
//   - []*Theme: the built-in themes.
//   - error: a failure to read or parse an embedded theme file.
func Builtin() ([]*Theme, error) {
	names, err := fs.Glob(builtinFiles, "builtin/*.toml")
	if err != nil {
		return nil, fmt.Errorf("load built-in themes: %w", err)
	}

	themes := make([]*Theme, 0, len(names)+1)

	for _, name := range names {
		data, readErr := builtinFiles.ReadFile(name)
		if readErr != nil {
			return nil, fmt.Errorf("load built-in themes: %w", readErr)
		}

		// Files are named NN-id.toml, so they sort in design order.
		_, id, _ := strings.Cut(strings.TrimSuffix(path.Base(name), ".toml"), "-")

		t, parseErr := Parse(id, data)
		if parseErr != nil {
			return nil, parseErr
		}

		themes = append(themes, t)
	}

	// Without gofi Light, IndexFunc returns -1 and the Terminal theme goes first.
	at := slices.IndexFunc(themes, func(th *Theme) bool { return th.ID == terminalAfter }) + 1

	return slices.Insert(themes, at, terminal()), nil
}

// Families returns the built-in theme families. ui.theme names a family or a single theme.
func Families() []Family {
	return []Family{
		{ID: "gofi", Name: "gofi", Dark: "gofi-dark", Light: "gofi-light"},
		{ID: "catppuccin", Name: "Catppuccin", Dark: "catppuccin-mocha", Light: "catppuccin-latte"},
		{ID: "tokyo-night", Name: "Tokyo Night", Dark: "tokyo-night", Light: "tokyo-night-day"},
		{ID: "gruvbox", Name: "Gruvbox", Dark: "gruvbox-dark", Light: "gruvbox-light"},
		{ID: "nord", Name: "Nord", Dark: "nord", Light: ""},
		{ID: "dracula", Name: "Dracula", Dark: "dracula", Light: ""},
		{ID: "rose-pine", Name: "Rosé Pine", Dark: "rose-pine", Light: "rose-pine-dawn"},
		{ID: "everforest", Name: "Everforest", Dark: "everforest-dark", Light: "everforest-light"},
		{ID: "kanagawa", Name: "Kanagawa", Dark: "kanagawa-wave", Light: "kanagawa-lotus"},
		{ID: "solarized", Name: "Solarized", Dark: "solarized-dark", Light: "solarized-light"},
		{ID: "one", Name: "One", Dark: "one-dark", Light: "one-light"},
	}
}

// Resolve picks the theme for a ui.theme value and the terminal's appearance. A family resolves
// to its variant for that appearance, or to its dark variant when it has no light one. A theme
// ID resolves to that theme whatever the appearance.
func Resolve(themes []*Theme, name string, appearance Appearance) (*Theme, error) {
	id := name

	for _, family := range Families() {
		if family.ID != name {
			continue
		}

		id = family.Dark
		if appearance == Light && family.Light != "" {
			id = family.Light
		}
	}

	for _, t := range themes {
		if t.ID == id {
			return t, nil
		}
	}

	return nil, fmt.Errorf("%w: %q", ErrUnknownTheme, name)
}
