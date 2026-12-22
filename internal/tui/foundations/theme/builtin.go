// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"embed"
	"fmt"
	"image/color"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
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

// The Terminal theme and where the theme picker lists it.
const (
	// terminalID is the ID of the Terminal theme, the ui.theme value that picks that theme.
	terminalID = "terminal"
	// terminalName is the name the theme picker lists the Terminal theme under.
	terminalName = "Terminal (ANSI)"
	// terminalAfter is the ID of the theme that the Terminal theme follows in [Builtin].
	terminalAfter = "gofi-light"
)

// The directory is embedded rather than builtin/*.toml. The package then compiles for the
// generator when no themes have been generated.
//
//go:embed builtin
var builtinFiles embed.FS

// Builtin returns the built-in themes in design order. That is the themes generated from the design
// tokens, with the Terminal theme after gofi Light.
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

	return slices.Insert(themes, at, Terminal()), nil
}

// Families returns the built-in theme families. The ui.theme setting is the ID of a family or of
// one theme.
//
// Returns:
//   - []Family: the families, in the order the theme picker lists them.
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

// Resolve picks the theme for a ui.theme value and the terminal's appearance. A family resolves to
// its variant for that appearance, or to its dark variant when it has no light one. A theme ID
// resolves to that theme whatever the appearance.
//
// Parameters:
//   - themes: the themes to choose from.
//   - name: the ID of a family or a theme.
//   - appearance: the terminal's appearance.
//
// Returns:
//   - *Theme: the theme.
//   - error: that no theme has the ID.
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

	return nil, fmt.Errorf("%w: %q", errUnknownTheme, name)
}

// Terminal returns the Terminal (ANSI) theme.
//
// It draws only with the terminal's default foreground and background and its 16 ANSI colors. This
// way gofi takes on the terminal's own color scheme, which can be light or dark.
//
// Because a light terminal draws the ANSI colors as dark text on a light background and a dark one
// the other way round, each token maps to a color that reads in both:
//
//   - "bg": the default background, and so for surface and surface-alt. Text in the default
//     foreground reads only on the default background. The window, the panels, the input fields,
//     and the buttons are drawn on it for that reason.
//   - border: bright black, a gray that reads on light and dark terminals.
//   - border-focus: cyan, the accent.
//   - text: the default foreground.
//   - text-muted: the default foreground. White is a light gray that fades into a light terminal,
//     so secondary text keeps the default foreground and the bold of titles sets them apart.
//   - text-dim: bright black.
//   - accent: cyan, the gofi brand color.
//   - accent-alt: magenta. It reads on light terminals, where yellow is the weakest ANSI color, and
//     stays apart from the yellow of warnings.
//   - accent-fg: black, drawn on the cyan accent. Black is near the background of a dark terminal
//     and the darkest color of a light one, so it reads on cyan in both.
//   - selection-bg: bright black. The cyan accent that the sidebar shows on its cursor row is
//     visible on it.
//   - selection-fg: bright white, which reads on bright black in both. The default foreground would
//     be dark on a light terminal.
//   - playing: magenta, the accent-alt.
//   - success: green.
//   - warning: yellow.
//   - error: red.
//   - progress-fill: cyan, the accent.
//   - progress-track: bright black.
//   - art-placeholder: bright black. It is a gray tile on light and dark terminals.
//
// The theme is exempt from the contrast policy the other themes meet, because the terminal sets the
// values of these colors. Because its background and text are the terminal's defaults, the theme
// picker shows it by black, red, green, blue, and white from the terminal's palette instead. The
// Settings › Appearance board shows it the same way.
//
// Returns:
//   - *Theme: the Terminal theme, with appearance [Auto].
func Terminal() *Theme {
	return &Theme{
		ID:         terminalID,
		Name:       terminalName,
		Appearance: Auto,
		colors: map[Token]color.Color{
			Background:     nil,
			Surface:        nil,
			SurfaceAlt:     nil,
			Border:         ansi.BrightBlack,
			BorderFocus:    ansi.Cyan,
			Text:           nil,
			TextMuted:      nil,
			TextDim:        ansi.BrightBlack,
			Accent:         ansi.Cyan,
			AccentAlt:      ansi.Magenta,
			AccentFg:       ansi.Black,
			SelectionBg:    ansi.BrightBlack,
			SelectionFg:    ansi.BrightWhite,
			Playing:        ansi.Magenta,
			Success:        ansi.Green,
			Warning:        ansi.Yellow,
			Error:          ansi.Red,
			ProgressFill:   ansi.Cyan,
			ProgressTrack:  ansi.BrightBlack,
			ArtPlaceholder: ansi.BrightBlack,
		},
	}
}

// paletteSample returns the colors of the terminal's palette that the theme picker shows a theme in
// the terminal's own colors by.
//
// Returns:
//   - []color.Color: black, red, green, blue, and white.
func paletteSample() []color.Color {
	return []color.Color{ansi.Black, ansi.Red, ansi.Green, ansi.Blue, ansi.White}
}
