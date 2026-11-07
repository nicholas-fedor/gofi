// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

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
)

// base16File is a base16 or base24 scheme in either layout tinted-theming has used. The flat
// layout puts the slots beside the scheme's name. The other layout holds them in a palette.
type base16File struct {
	// Slots are the flat layout's slots, base00 to base0F or base17. They also hold any key the
	// file has that no field below names, which ParseBase16 then refuses.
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
	systemBase16 = FormatBase16
	// systemBase24 is a scheme of 24 slots, base16's and eight more.
	systemBase24 = FormatBase24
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

// ParseBase16 reads a base16 or base24 scheme, decoded strictly: a key the scheme format does not
// have, a key twice, a value of the wrong type, or a second document is an error. The tokens
// take the slots the scheme format gives each use, which base24 shares with base16:
//
//   - base00, the default background: bg, accent-fg.
//   - base01, the lighter background: surface, art-placeholder.
//   - base02, the selection background: surface-alt, selection-bg, progress-track.
//   - base03, comments: border, text-dim.
//   - base04, the dark foreground: text-muted.
//   - base05, the default foreground: text.
//   - base06, the light foreground: selection-fg.
//   - base08, red: error.
//   - base0A, yellow: warning.
//   - base0B, green: success.
//   - base0D, blue: accent, border-focus, progress-fill.
//   - base0E, magenta: accent-alt, playing.
//
// base07, base09, base0C and base0F, and base24's base10 to base17, have no token. A scheme that
// says its variant takes it, and otherwise a background darker than the foreground makes it
// dark.
//
// Parameters:
//   - id: the theme ID.
//   - data: the file.
//
// Returns:
//   - *Theme: the theme.
//   - string: the scheme's own name, or "" when it gives none.
//   - string: base16 or base24.
//   - error: an error wrapping ErrInvalidTheme for a file that is not a scheme, a missing slot
//     or a bad color.
//
//nolint:nonamedreturns // Same-type returns need names.
func ParseBase16(id string, data []byte) (th *Theme, name, system string, err error) {
	file, err := decodeBase16(data)
	if err != nil {
		return nil, "", "", fmt.Errorf("%w: %s: %w", ErrInvalidTheme, id, err)
	}

	slots := canonicalSlots(file.Palette)
	if len(slots) == 0 {
		slots = canonicalSlots(file.Slots)
	}

	colors := make(map[Token]string, len(Tokens()))

	for tok, slot := range base16Tokens() {
		value, ok := slots[slot]
		if !ok {
			return nil, "", "", fmt.Errorf("%w: %s: no %s", ErrInvalidTheme, id, slot)
		}

		rgb, hexErr := parseBareHex(strings.TrimSpace(value))
		if hexErr != nil {
			return nil, "", "", fmt.Errorf("%w: %s: %s: %w", ErrInvalidTheme, id, slot, hexErr)
		}

		colors[tok] = Hex(rgb)
	}

	appearance, err := base16Appearance(file.Variant, colors)
	if err != nil {
		return nil, "", "", err
	}

	th, err = New(id, id, appearance, colors)
	if err != nil {
		return nil, "", "", err
	}

	return th, cmp.Or(file.Name, file.Scheme), base16System(&file, slots), nil
}

// looksBase16 reports whether data names base00, as every base16 and base24 scheme does.
//
// Parameters:
//   - data: the file.
//
// Returns:
//   - bool: whether the file reads as a scheme.
func looksBase16(data []byte) bool {
	return bytes.Contains(data, []byte("base00"))
}

// base16Appearance returns a scheme's appearance: its variant when it says one, or else dark for
// a background darker than its foreground.
//
// Parameters:
//   - variant: the scheme's variant, or "".
//   - colors: the tokens' colors.
//
// Returns:
//   - Appearance: [Dark] or [Light].
//   - error: an error wrapping ErrInvalidTheme for a variant that is not dark or light.
func base16Appearance(variant string, colors map[Token]string) (Appearance, error) {
	switch variant {
	case "dark":
		return Dark, nil
	case "light":
		return Light, nil
	case "":
		bg, bgErr := ParseHex(colors[Background])
		fg, fgErr := ParseHex(colors[Text])

		err := errors.Join(bgErr, fgErr)
		if err != nil {
			return 0, fmt.Errorf("%w: %w", ErrInvalidTheme, err)
		}

		if luminance(bg) < luminance(fg) {
			return Dark, nil
		}

		return Light, nil
	default:
		return 0, fmt.Errorf("%w: variant %q is not dark or light", ErrInvalidTheme, variant)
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

// base16Tokens returns the slot each token takes, as ParseBase16 lists them.
//
// Returns:
//   - map[Token]string: the slots, by token.
func base16Tokens() map[Token]string {
	return map[Token]string{
		Background: "base00", AccentFg: "base00",
		Surface: "base01", ArtPlaceholder: "base01",
		SurfaceAlt: "base02", SelectionBg: "base02", ProgressTrack: "base02",
		Border: "base03", TextDim: "base03",
		TextMuted:   "base04",
		Text:        "base05",
		SelectionFg: "base06",
		Error:       "base08",
		Warning:     "base0A",
		Success:     "base0B",
		Accent:      "base0D", BorderFocus: "base0D", ProgressFill: "base0D",
		AccentAlt: "base0E", Playing: "base0E",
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
