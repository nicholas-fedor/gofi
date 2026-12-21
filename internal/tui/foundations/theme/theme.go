// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

//go:generate -command gen go run ./internal/gen ../../../../design/tokens.json builtin
//go:generate gen ../../../../docs/assets/css/custom.css ../../../../docs/root/site.css

import (
	"errors"
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Token is a semantic color name from the design.
type Token string

// Appearance is whether a theme has a dark or a light background, or takes the terminal's own.
type Appearance int

// Theme assigns a color to every token.
type Theme struct {
	// colors has the color of every token. It is a [color.RGBA] for a fixed color, an
	// [ansi.BasicColor] for a color of the terminal's palette, or nil for the terminal's default.
	colors map[Token]color.Color
	// ID is the name used in the ui.theme setting.
	ID string
	// Name is the display name.
	Name string
	// Appearance is the background the theme is made for.
	Appearance Appearance
}

// file is the TOML form of a theme.
type file struct {
	// Colors maps each token name to its color, which is "#RRGGBB", an ANSI color name, or
	// "default".
	Colors map[string]string `toml:"colors"`
	// Name is the display name.
	Name string `toml:"name"`
	// Appearance is "dark", "light", or "auto".
	Appearance string `toml:"appearance"`
}

// Semantic tokens, in design order.
const (
	Background     Token = "bg"
	Surface        Token = "surface"
	SurfaceAlt     Token = "surface-alt"
	Border         Token = "border"
	BorderFocus    Token = "border-focus"
	Text           Token = "text"
	TextMuted      Token = "text-muted"
	TextDim        Token = "text-dim"
	Accent         Token = "accent"
	AccentAlt      Token = "accent-alt"
	AccentFg       Token = "accent-fg"
	SelectionBg    Token = "selection-bg"
	SelectionFg    Token = "selection-fg"
	Playing        Token = "playing"
	Success        Token = "success"
	Warning        Token = "warning"
	Error          Token = "error"
	ProgressFill   Token = "progress-fill"
	ProgressTrack  Token = "progress-track"
	ArtPlaceholder Token = "art-placeholder"
)

// Appearances.
const (
	// Dark is a theme drawn on a dark background.
	Dark Appearance = iota + 1
	// Light is a theme drawn on a light background.
	Light
	// Auto is a theme drawn in the terminal's own colors, which suits a dark or a light terminal.
	Auto
)

var (
	// ErrInvalidTheme is returned for a theme file that is missing tokens or has bad values.
	ErrInvalidTheme = errors.New("invalid theme")
	// errUnknownTheme is returned for a theme name that is not built in.
	errUnknownTheme = errors.New("unknown theme")
)

// swatchTokens returns the tokens whose colors the theme picker shows a theme by, from left to
// right. The Settings › Appearance board shows them that way.
//
// Returns:
//   - []Token: the background, surface, accent, second accent, and text tokens.
func swatchTokens() []Token {
	return []Token{Background, Surface, Accent, AccentAlt, Text}
}

// Tokens returns every token in design order.
//
// Returns:
//   - []Token: the 20 semantic tokens.
func Tokens() []Token {
	return []Token{
		Background,
		Surface,
		SurfaceAlt,
		Border,
		BorderFocus,
		Text,
		TextMuted,
		TextDim,
		Accent,
		AccentAlt,
		AccentFg,
		SelectionBg,
		SelectionFg,
		Playing,
		Success,
		Warning,
		Error,
		ProgressFill,
		ProgressTrack,
		ArtPlaceholder,
	}
}

// String returns the appearance as a theme file names it.
//
// Returns:
//   - string: "dark", "light", or "auto", or "unknown" for any other value.
func (a Appearance) String() string {
	switch a {
	case Dark:
		return "dark"
	case Light:
		return "light"
	case Auto:
		return "auto"
	default:
		return "unknown"
	}
}

// ParseAppearance parses an appearance as a theme file names it.
//
// Parameters:
//   - name: "dark", "light", or "auto".
//
// Returns:
//   - Appearance: the appearance.
//   - error: an error wrapping ErrInvalidTheme for any other name.
func ParseAppearance(name string) (Appearance, error) {
	switch name {
	case "dark":
		return Dark, nil
	case "light":
		return Light, nil
	case "auto":
		return Auto, nil
	default:
		return 0, fmt.Errorf("%w: appearance %q is not dark, light or auto", ErrInvalidTheme, name)
	}
}

// New builds a theme from token colors, none of which may be missing. Each color is "#RRGGBB", the
// name of one of the 16 ANSI colors, such as "cyan" or "bright-black", or "default" for the
// terminal's default foreground or background.
//
// Parameters:
//   - id: the theme ID.
//   - name: the display name.
//   - appearance: the background the theme is made for.
//   - colors: the color of every token.
//
// Returns:
//   - *Theme: the theme.
//   - error: an error wrapping ErrInvalidTheme for a missing or unknown token or a bad color.
func New(id, name string, appearance Appearance, colors map[Token]string) (*Theme, error) {
	result := &Theme{
		ID:         id,
		Name:       name,
		Appearance: appearance,
		colors:     make(map[Token]color.Color),
	}

	for _, tok := range Tokens() {
		value, ok := colors[tok]
		if !ok {
			return nil, fmt.Errorf("%w: %s has no %s color", ErrInvalidTheme, id, tok)
		}

		c, err := parseColor(value)
		if err != nil {
			return nil, fmt.Errorf("%w: %s %s: %w", ErrInvalidTheme, id, tok, err)
		}

		result.colors[tok] = c
	}

	for tok := range colors {
		if _, ok := result.colors[tok]; !ok {
			return nil, fmt.Errorf("%w: %s has unknown token %s", ErrInvalidTheme, id, tok)
		}
	}

	return result, nil
}

// Parse reads a theme in gofi TOML.
//
// Parameters:
//   - id: the theme ID.
//   - data: the TOML document.
//
// Returns:
//   - *Theme: the theme.
//   - error: an error wrapping ErrInvalidTheme for a malformed document.
func Parse(id string, data []byte) (*Theme, error) {
	var parsed file

	err := toml.Unmarshal(data, &parsed)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrInvalidTheme, id, err)
	}

	appearance, err := ParseAppearance(parsed.Appearance)
	if err != nil {
		return nil, err
	}

	colors := make(map[Token]string, len(parsed.Colors))
	for key, value := range parsed.Colors {
		colors[Token(key)] = value
	}

	return New(id, parsed.Name, appearance, colors)
}

// HasColors reports whether data is gofi TOML with a colors table, which [Parse] reads.
//
// Parameters:
//   - data: the document.
//
// Returns:
//   - bool: whether data decodes as gofi TOML and names at least one color.
func HasColors(data []byte) bool {
	var parsed file

	return toml.Unmarshal(data, &parsed) == nil && len(parsed.Colors) > 0
}

// Color returns a token's color, which a cell style takes as it is.
//
// Parameters:
//   - tok: the token.
//
// Returns:
//   - [color.Color]: a [color.RGBA] for a fixed color, an [ansi.BasicColor] for one of the
//     terminal's 16 colors, or nil for the terminal's default foreground or background, whichever
//     the token is drawn as.
func (t *Theme) Color(tok Token) color.Color {
	return t.colors[tok]
}

// Encode writes the theme as gofi TOML, with tokens in design order.
//
// Returns:
//   - []byte: the TOML document, which Parse reads back to the same theme.
func (t *Theme) Encode() []byte {
	tokens := Tokens()
	lines := make([]string, 0, len(tokens))

	for _, tok := range tokens {
		lines = append(lines, string(tok)+" = "+strconv.Quote(formatColor(t.colors[tok]))+"\n")
	}

	return []byte("name = " + strconv.Quote(t.Name) + "\n" +
		"appearance = " + strconv.Quote(t.Appearance.String()) + "\n\n[colors]\n" +
		strings.Join(lines, ""))
}

// RGB returns a token's fixed color for checks that need its red, green, and blue values, such as
// contrast ratios.
//
// Parameters:
//   - tok: the token.
//
// Returns:
//   - [color.RGBA]: the fixed color, or the zero color when the token has none.
//   - bool: false when the token takes a color of the terminal, whose values the terminal sets.
func (t *Theme) RGB(tok Token) (color.RGBA, bool) {
	rgb, ok := t.colors[tok].(color.RGBA)

	return rgb, ok
}

// Swatches returns the background, surface, accent, second accent, and text colors the theme picker
// shows the theme by, from left to right.
//
// A theme drawn on the terminal's default background, such as the Terminal theme, has colors a
// swatch cannot show, so it shows a sample of the terminal's palette instead.
//
// Returns:
//   - []color.Color: the colors.
func (t *Theme) Swatches() []color.Color {
	if t.Color(Background) == nil {
		return paletteSample()
	}

	tokens := swatchTokens()
	colors := make([]color.Color, 0, len(tokens))

	for _, tok := range tokens {
		colors = append(colors, t.Color(tok))
	}

	return colors
}
