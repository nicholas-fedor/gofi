// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package importer

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Ghostty theme keys and the surfaces a Ghostty theme lacks.
const (
	// ghosttyPalette names a palette entry, as "palette = N=#RRGGBB".
	ghosttyPalette = "palette"
	// ghosttyBackground names the default background.
	ghosttyBackground = "background"
	// ghosttyForeground names the default foreground.
	ghosttyForeground = "foreground"
	// paletteColors is how many palette entries the Terminal theme's colors come from.
	paletteColors = 16
	// surfaceMix is how far the surface is mixed from the background toward the foreground.
	surfaceMix = 0.04
	// surfaceAltMix is how far surface-alt is mixed from the background toward the foreground.
	surfaceAltMix = 0.08
)

// errNotGhostty is returned for a Ghostty theme without the colors gofi maps.
var errNotGhostty = errors.New("not a Ghostty theme")

// parseGhostty reads a Ghostty theme of "key = value" lines. It reads the default background and
// foreground, and the palette from lines of "palette = N=#RRGGBB".
//
// It skips the other keys and "#" comments, and takes colors without the "#" too.
//
// The tokens take their colors as the Terminal theme maps them, from the palette, the background,
// and the foreground in place of the terminal's. The surface and surface-alt are the exceptions,
// since Ghostty has no colors for them, so they are mixed from the background toward the
// foreground.
//
// A background darker than the foreground makes the theme dark.
//
// Parameters:
//   - id: the theme ID.
//   - name: the display name.
//   - data: the file.
//
// Returns:
//   - *theme.Theme: the theme.
//   - error: an error wrapping ErrInvalidTheme for a bad color, or for a file without the
//     background, the foreground, or a palette entry the mapping needs.
func parseGhostty(id, name string, data []byte) (*theme.Theme, error) {
	palette, bg, fg, err := readGhostty(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", theme.ErrInvalidTheme, id, err)
	}

	colors := make(map[theme.Token]string, len(theme.Tokens()))

	term := theme.Terminal()

	for _, tok := range theme.Tokens() {
		switch c := term.Color(tok).(type) {
		case ansi.BasicColor:
			entry, ok := palette[int(c)]
			if !ok {
				return nil, fmt.Errorf("%w: %s: no palette entry %d", theme.ErrInvalidTheme, id, int(c))
			}

			colors[tok] = theme.Hex(entry)
		default:
			// A token the Terminal theme draws in a default color takes the file's background
			// if it is a fill, and the file's foreground if it is text.
			colors[tok] = theme.Hex(fg)
			if tok == theme.Background || tok == theme.Surface || tok == theme.SurfaceAlt {
				colors[tok] = theme.Hex(bg)
			}
		}
	}

	colors[theme.Surface] = theme.Hex(theme.Mix(bg, fg, surfaceMix))
	colors[theme.SurfaceAlt] = theme.Hex(theme.Mix(bg, fg, surfaceAltMix))

	appearance := theme.Light
	if theme.Luminance(bg) < theme.Luminance(fg) {
		appearance = theme.Dark
	}

	return theme.New(id, name, appearance, colors) //nolint:wrapcheck // New wraps ErrInvalidTheme and names the theme.
}

// looksGhostty reports whether data has the background or a palette entry as Ghostty writes
// them.
//
// Parameters:
//   - data: the file.
//
// Returns:
//   - bool: whether the file reads as a Ghostty theme.
func looksGhostty(data []byte) bool {
	lines := bufio.NewScanner(bytes.NewReader(data))

	for lines.Scan() {
		key, _, ok := strings.Cut(lines.Text(), "=")
		if ok && (strings.TrimSpace(key) == ghosttyPalette || strings.TrimSpace(key) == ghosttyBackground) {
			return true
		}
	}

	return false
}

// readGhostty reads a Ghostty theme's palette and its default background and foreground.
//
// Parameters:
//   - data: the file.
//
// Returns:
//   - map[int][color.RGBA]: the palette entries, by number.
//   - [color.RGBA]: the background.
//   - [color.RGBA]: the foreground.
//   - error: the failure of a theme that lacks the background or the foreground, or of a bad color.
//
//nolint:nonamedreturns // Same-type returns need names.
func readGhostty(data []byte) (palette map[int]color.RGBA, bg, fg color.RGBA, err error) {
	palette = make(map[int]color.RGBA, paletteColors)

	var hasBG, hasFG bool

	lines := bufio.NewScanner(bytes.NewReader(data))
	for lines.Scan() {
		key, value, ok := ghosttyLine(lines.Text())

		switch {
		case !ok:
			continue
		case key == ghosttyPalette:
			err = readPaletteEntry(palette, value)
		case key == ghosttyBackground:
			bg, err = parseBareHex(value)
			hasBG = true
		case key == ghosttyForeground:
			fg, err = parseBareHex(value)
			hasFG = true
		default:
			// gofi does not read the other keys, such as the cursor's colors.
		}

		if err != nil {
			return nil, bg, fg, err
		}
	}

	if !hasBG || !hasFG {
		return nil, bg, fg, errNotGhostty
	}

	return palette, bg, fg, nil
}

// ghosttyLine splits a Ghostty line into its key and value.
//
// Parameters:
//   - line: the line.
//
// Returns:
//   - string: the key.
//   - string: the value.
//   - bool: false for a comment or a line without a value.
//
//nolint:nonamedreturns // Same-type returns need names.
func ghosttyLine(line string) (key, value string, ok bool) {
	key, value, ok = strings.Cut(line, "=")
	key, value = strings.TrimSpace(key), strings.TrimSpace(value)

	return key, value, ok && !strings.HasPrefix(key, "#")
}

// readPaletteEntry reads "N=#RRGGBB" into palette.
//
// Parameters:
//   - palette: the entries read so far.
//   - value: the entry.
//
// Returns:
//   - error: a bad number or color.
func readPaletteEntry(palette map[int]color.RGBA, value string) error {
	number, hex, ok := strings.Cut(value, "=")
	if !ok {
		return fmt.Errorf("palette entry %q: %w", value, errNotGhostty)
	}

	index, err := strconv.Atoi(strings.TrimSpace(number))
	if err != nil {
		return fmt.Errorf("palette entry %q: %w", value, errNotGhostty)
	}

	c, err := parseBareHex(strings.TrimSpace(hex))
	if err != nil {
		return err
	}

	palette[index] = c

	return nil
}

// parseBareHex parses "#RRGGBB" or "RRGGBB".
//
// Parameters:
//   - value: the color.
//
// Returns:
//   - [color.RGBA]: the color.
//   - error: a value that is neither.
func parseBareHex(value string) (color.RGBA, error) {
	if !strings.HasPrefix(value, "#") {
		value = "#" + value
	}

	return theme.ParseHex(value) //nolint:wrapcheck // ParseHex's error names the value that is not #RRGGBB.
}
