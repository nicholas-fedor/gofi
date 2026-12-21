// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package importer

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// base16File is a base16 or base24 scheme in either layout tinted-theming has used. The flat
// layout puts the slots beside the scheme's name. The other layout holds them in a palette.
type base16File struct {
	// Slots are the flat layout's slots, base00 to base0F or base17. The map also takes every other
	// key of the file that no field below has, and a file with such a key is refused.
	Slots map[string]string `yaml:",inline"`
	// Palette is the palette layout's slots.
	Palette map[string]string `yaml:"palette"`
	// System is base16 or base24, in the palette layout.
	System string `yaml:"system"`
	// Name is the scheme's name, in the palette layout.
	Name string `yaml:"name"`
	// Scheme is the scheme's name, in the flat layout.
	Scheme string `yaml:"scheme"`
	// Author is who made the scheme.
	Author string `yaml:"author"`
	// Description describes the scheme.
	Description string `yaml:"description"`
	// Slug is the scheme's short name.
	Slug string `yaml:"slug"`
	// Variant is dark or light, in the palette layout.
	Variant string `yaml:"variant"`
}

// Scheme systems.
const (
	// systemBase16 is a scheme of 16 slots.
	systemBase16 = formatBase16
	// systemBase24 is a scheme of 24 slots, base16's, and eight more.
	systemBase24 = formatBase24
	// slotPrefix starts every slot's name.
	slotPrefix = "base"
)

var (
	// slotName matches a base16 or base24 slot, base00 to base17, in either case.
	slotName = regexp.MustCompile(`^(?i)base(0[0-9A-F]|1[0-7])$`)
	// errNotBase16 is returned for a file that is not a base16 or base24 scheme.
	errNotBase16 = errors.New("not a base16 or base24 scheme")
	// errMoreDocuments is returned for a scheme file with more than one YAML document.
	errMoreDocuments = errors.New("more than one YAML document")
)

// parseBase16 reads a base16 or base24 scheme, decoded strictly. A key the scheme format does not
// have, a key twice, a value of the wrong type, and a second document are errors.
//
// The tokens take the slots the scheme format gives each use, which base24 shares with base16:
//
//   - base00, the default background, gives "bg" and accent-fg.
//   - base01, the lighter background, gives surface and art-placeholder.
//   - base02, the selection background, gives surface-alt, selection-bg, and progress-track.
//   - base03, the color of comments, gives border and text-dim.
//   - base04, the dark foreground, gives text-muted.
//   - base05, the default foreground, gives text.
//   - base06, the light foreground, gives selection-fg.
//   - base08, red, gives error.
//   - base0A, yellow, gives warning.
//   - base0B, green, gives success.
//   - base0D, blue, gives accent, border-focus, and progress-fill.
//   - base0E, magenta, gives accent-alt and playing.
//
// base07, base09, base0C, and base0F, and base24's base10 to base17, have no token. A scheme that
// says its variant takes it, and otherwise a background darker than the foreground makes it dark.
//
// Parameters:
//   - id: the theme ID.
//   - data: the file.
//
// Returns:
//   - *theme.Theme: the theme.
//   - string: the scheme's own name, or "" when it gives none.
//   - string: base16 or base24.
//   - error: an error wrapping ErrInvalidTheme for a file that is not a scheme, a missing slot, or
//     a bad color.
//
//nolint:nonamedreturns // Same-type returns need names.
func parseBase16(id string, data []byte) (th *theme.Theme, name, system string, err error) {
	file, err := decodeBase16(data)
	if err != nil {
		return nil, "", "", fmt.Errorf("%w: %s: %w", theme.ErrInvalidTheme, id, err)
	}

	slots := canonicalSlots(file.Palette)
	if len(slots) == 0 {
		slots = canonicalSlots(file.Slots)
	}

	colors := make(map[theme.Token]string, len(theme.Tokens()))

	for tok, slot := range base16Tokens() {
		value, ok := slots[slot]
		if !ok {
			return nil, "", "", fmt.Errorf("%w: %s: no %s", theme.ErrInvalidTheme, id, slot)
		}

		rgb, hexErr := parseBareHex(strings.TrimSpace(value))
		if hexErr != nil {
			return nil, "", "", fmt.Errorf("%w: %s: %s: %w", theme.ErrInvalidTheme, id, slot, hexErr)
		}

		colors[tok] = theme.Hex(rgb)
	}

	appearance, err := base16Appearance(file.Variant, colors)
	if err != nil {
		return nil, "", "", err
	}

	th, err = theme.New(id, id, appearance, colors)
	if err != nil {
		return nil, "", "", err //nolint:wrapcheck // New wraps ErrInvalidTheme and names the theme.
	}

	return th, cmp.Or(file.Name, file.Scheme), base16System(&file, slots), nil
}

// looksBase16 reports whether data names base00.
//
// Parameters:
//   - data: the file.
//
// Returns:
//   - bool: whether the file reads as a scheme.
func looksBase16(data []byte) bool {
	return bytes.Contains(data, []byte("base00"))
}

// base16Appearance returns a scheme's appearance. That is its variant when it says one, or else
// dark for a background darker than its foreground.
//
// Parameters:
//   - variant: the scheme's variant, or "".
//   - colors: the tokens' colors.
//
// Returns:
//   - Appearance: [theme.Dark] or [theme.Light].
//   - error: an error wrapping ErrInvalidTheme for a variant that is not dark or light.
func base16Appearance(variant string, colors map[theme.Token]string) (theme.Appearance, error) {
	switch variant {
	case "dark":
		return theme.Dark, nil
	case "light":
		return theme.Light, nil
	case "":
		bg, bgErr := theme.ParseHex(colors[theme.Background])
		fg, fgErr := theme.ParseHex(colors[theme.Text])

		err := errors.Join(bgErr, fgErr)
		if err != nil {
			return 0, fmt.Errorf("%w: %w", theme.ErrInvalidTheme, err)
		}

		if theme.Luminance(bg) < theme.Luminance(fg) {
			return theme.Dark, nil
		}

		return theme.Light, nil
	default:
		return 0, fmt.Errorf("%w: variant %q is not dark or light", theme.ErrInvalidTheme, variant)
	}
}

// base16System returns base24 for a scheme that says so or has base24's slots, or else base16.
//
// Parameters:
//   - file: the scheme.
//   - slots: its slots.
//
// Returns:
//   - string: base16 or base24.
func base16System(file *base16File, slots map[string]string) string {
	if file.System == systemBase24 || slots["base10"] != "" {
		return systemBase24
	}

	return systemBase16
}

// base16Tokens returns the slot each token takes.
//
// Returns:
//   - map[theme.Token]string: the slots, by token.
func base16Tokens() map[theme.Token]string {
	return map[theme.Token]string{
		theme.Background: "base00", theme.AccentFg: "base00",
		theme.Surface: "base01", theme.ArtPlaceholder: "base01",
		theme.SurfaceAlt: "base02", theme.SelectionBg: "base02", theme.ProgressTrack: "base02",
		theme.Border: "base03", theme.TextDim: "base03",
		theme.TextMuted:   "base04",
		theme.Text:        "base05",
		theme.SelectionFg: "base06",
		theme.Error:       "base08",
		theme.Warning:     "base0A",
		theme.Success:     "base0B",
		theme.Accent:      "base0D", theme.BorderFocus: "base0D", theme.ProgressFill: "base0D",
		theme.AccentAlt: "base0E", theme.Playing: "base0E",
	}
}

// decodeBase16 decodes a scheme file strictly and checks that every slot it has is one a scheme
// may have.
//
// Parameters:
//   - data: the file.
//
// Returns:
//   - base16File: the scheme.
//   - error: the decode failure, the failure of a file with more than one YAML document, or the
//     failure of a file that is not a scheme, with a key no scheme has or a system that is not
//     base16 or base24.
func decodeBase16(data []byte) (base16File, error) {
	loader, err := yaml.NewLoader(bytes.NewReader(data), yaml.WithKnownFields(), yaml.WithUniqueKeys(true))
	if err != nil {
		return base16File{}, fmt.Errorf("read scheme: %w", err)
	}

	var file base16File

	err = loader.Load(&file)
	if err != nil {
		return base16File{}, fmt.Errorf("read scheme: %w", err)
	}

	var extra any

	err = loader.Load(&extra)
	if !errors.Is(err, io.EOF) {
		return base16File{}, errMoreDocuments
	}

	err = checkSlots(file.Slots, file.Palette)
	if err != nil {
		return base16File{}, err
	}

	if file.System != "" && file.System != systemBase16 && file.System != systemBase24 {
		return base16File{}, fmt.Errorf("%w: system %q", errNotBase16, file.System)
	}

	return file, nil
}

// checkSlots checks that every key of the slots is a slot a scheme may have.
//
// Parameters:
//   - layouts: the slots of each layout.
//
// Returns:
//   - error: the failure of a file that is not a scheme, naming the first key that is not a slot.
func checkSlots(layouts ...map[string]string) error {
	for _, slots := range layouts {
		for _, key := range slices.Sorted(maps.Keys(slots)) {
			if !slotName.MatchString(key) {
				return fmt.Errorf("%w: key %q", errNotBase16, key)
			}
		}
	}

	return nil
}

// canonicalSlots returns slots keyed as the scheme format spells them, such as base0A.
//
// Parameters:
//   - slots: the slots, keyed in either case.
//
// Returns:
//   - map[string]string: the slots.
func canonicalSlots(slots map[string]string) map[string]string {
	canonical := make(map[string]string, len(slots))

	for key, value := range slots {
		canonical[slotPrefix+strings.ToUpper(key[len(slotPrefix):])] = value
	}

	return canonical
}
