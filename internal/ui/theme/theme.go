// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package theme maps gofi's semantic color tokens to colors. The TUI draws only with tokens, so
// a theme changes every color at once.
//
// Built-in themes are generated from the locked design tokens in docs/design/tokens.json.
package theme

//go:generate go run ./internal/gen ../../../docs/design/tokens.json builtin

import (
	"encoding/hex"
	"errors"
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Token is a semantic color name from the design.
type Token string

// Appearance is whether a theme has a dark or a light background.
type Appearance int

// Theme assigns a color to every token.
type Theme struct {
	colors     map[Token]color.RGBA
	ID         string
	Name       string
	Appearance Appearance
}

// file is the TOML form of a theme.
type file struct {
	Colors     map[string]string `toml:"colors"`
	Name       string            `toml:"name"`
	Appearance string            `toml:"appearance"`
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
	Dark Appearance = iota + 1
	Light
)

const (
	// hexLen is the length of a "#RRGGBB" color.
	hexLen = 7
	// opaque is the alpha of a solid color.
	opaque = 0xFF
)

var (
	// ErrInvalidTheme is returned for a theme file that is missing tokens or has bad values.
	ErrInvalidTheme = errors.New("invalid theme")
	// ErrUnknownTheme is returned for a theme name that is not built in.
	ErrUnknownTheme = errors.New("unknown theme")
	// errBadColor is returned for a color that is not "#RRGGBB".
	errBadColor = errors.New("color is not #RRGGBB")
)

// Tokens returns every token in design order.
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

// String returns "dark" or "light".
func (a Appearance) String() string {
	switch a {
	case Dark:
		return "dark"
	case Light:
		return "light"
	default:
		return "unknown"
	}
}

// ParseAppearance parses "dark" or "light".
func ParseAppearance(name string) (Appearance, error) {
	switch name {
	case "dark":
		return Dark, nil
	case "light":
		return Light, nil
	default:
		return 0, fmt.Errorf("%w: appearance %q is not dark or light", ErrInvalidTheme, name)
	}
}

// New builds a theme from token colors given as "#RRGGBB". Every token must be present.
func New(id, name string, appearance Appearance, colors map[Token]string) (*Theme, error) {
	result := &Theme{
		ID:         id,
		Name:       name,
		Appearance: appearance,
		colors:     make(map[Token]color.RGBA),
	}

	for _, tok := range Tokens() {
		value, ok := colors[tok]
		if !ok {
			return nil, fmt.Errorf("%w: %s has no %s color", ErrInvalidTheme, id, tok)
		}

		c, err := ParseHex(value)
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

// Color returns the color of tok.
func (t *Theme) Color(tok Token) color.RGBA {
	return t.colors[tok]
}

// Encode writes the theme as gofi TOML, with tokens in design order.
func (t *Theme) Encode() []byte {
	tokens := Tokens()
	lines := make([]string, 0, len(tokens))

	for _, tok := range tokens {
		lines = append(lines, string(tok)+" = "+strconv.Quote(Hex(t.colors[tok]))+"\n")
	}

	return []byte("name = " + strconv.Quote(t.Name) + "\n" +
		"appearance = " + strconv.Quote(t.Appearance.String()) + "\n\n[colors]\n" +
		strings.Join(lines, ""))
}

// ParseHex parses "#RRGGBB".
func ParseHex(value string) (color.RGBA, error) {
	if len(value) != hexLen || value[0] != '#' {
		return color.RGBA{}, fmt.Errorf("%w: %q", errBadColor, value)
	}

	rgb, err := hex.DecodeString(value[1:])
	if err != nil {
		return color.RGBA{}, fmt.Errorf("%w: %q", errBadColor, value)
	}

	return color.RGBA{R: rgb[0], G: rgb[1], B: rgb[2], A: opaque}, nil
}

// Hex formats c as "#RRGGBB".
func Hex(c color.RGBA) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}
