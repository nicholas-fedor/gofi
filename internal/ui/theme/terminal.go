// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"image/color"

	"github.com/charmbracelet/x/ansi"
)

// The Terminal theme and where the theme picker lists it.
const (
	// TerminalID is the ID of the Terminal theme, the ui.theme value that picks it.
	TerminalID = "terminal"
	// terminalName is the name the theme picker lists the Terminal theme under.
	terminalName = "Terminal (ANSI)"
	// terminalAfter is the ID of the theme that the Terminal theme follows in [Builtin], as the
	// Settings › Appearance board lists it.
	terminalAfter = "gofi-light"
)

// terminal returns the Terminal (ANSI) theme. It draws only with the terminal's default
// foreground and background and its 16 ANSI colors. This way gofi takes on the terminal's own
// color scheme, light or dark. A light terminal draws the ANSI colors as dark text on a light
// background and a dark one the other way round, so every token maps to a color that reads in
// both:
//
//   - bg, surface and surface-alt: the default background. Text in the default foreground
//     reads only on the default background, so the window, the panels, the input fields and the
//     buttons all sit on it.
//   - border: bright black, the gray that reads on light and dark terminals.
//   - border-focus: cyan, the accent.
//   - text: the default foreground.
//   - text-muted: the default foreground. White is a light gray that fades into a light
//     terminal, so secondary text keeps the default foreground and the bold of titles sets them
//     apart.
//   - text-dim: bright black.
//   - accent: cyan, the gofi brand color.
//   - accent-alt: magenta. It reads on light terminals, where yellow is the weakest ANSI color.
//     It also stays apart from the yellow of warnings.
//   - accent-fg: black, drawn on the cyan accent. Black is near the background of a dark
//     terminal and the darkest color of a light one, so it reads on cyan in both.
//   - selection-bg: bright black, so the cyan accent the sidebar draws on the cursor row stays
//     visible.
//   - selection-fg: bright white, which reads on bright black in both. The default foreground
//     would be dark on a light terminal.
//   - playing: magenta, the accent-alt, as in the gofi themes.
//   - success: green.
//   - warning: yellow.
//   - error: red.
//   - progress-fill: cyan, the accent.
//   - progress-track: bright black, as the borders.
//   - art-placeholder: bright black, a gray tile on light and dark terminals.
//
// The terminal sets the values of these colors, so the theme is exempt from the contrast policy
// the other themes meet. Its background and text are the terminal's defaults, so the theme
// picker shows it by a sample of the terminal's palette instead: black, red, green, blue and
// white. The Settings › Appearance board shows it the same way.
//
// Returns:
//   - *Theme: the Terminal theme, with appearance [Auto].
func terminal() *Theme {
	return &Theme{
		ID:         TerminalID,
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

// paletteSample returns the colors of the terminal's palette that the theme picker shows a theme
// in the terminal's own colors by, as the Settings › Appearance board shows the Terminal theme.
//
// Returns:
//   - []color.Color: black, red, green, blue and white.
func paletteSample() []color.Color {
	return []color.Color{ansi.Black, ansi.Red, ansi.Green, ansi.Blue, ansi.White}
}
