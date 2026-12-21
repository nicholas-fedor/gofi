// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package importer

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Imported is a theme file read for import, with the theme as the file gives it, the copy that
// meets the contrast policy, and what changed.
type Imported struct {
	// Original is the theme as the file gives it.
	Original *theme.Theme
	// Adjusted is the copy whose colors meet the contrast policy, as far as they can.
	Adjusted *theme.Theme
	// Format is the file's format, which is gofi, Ghostty, base16, or base24.
	Format string
	// Adjustments are the colors [theme.Adjust] changed.
	Adjustments []theme.Adjustment
	// Unmet are the pairs that the adjusted copy still does not meet.
	Unmet []theme.Rule
}

// The formats an import reads.
const (
	// formatGofi is gofi's own TOML.
	formatGofi = "gofi"
	// FormatGhostty is a Ghostty theme.
	FormatGhostty = "Ghostty"
	// formatBase16 is a base16 scheme.
	formatBase16 = "base16"
	// formatBase24 is a base24 scheme.
	formatBase24 = "base24"
	// firstSuffix is the number a theme whose ID or name is taken first tries.
	firstSuffix = 2
)

// errUnknownFormat is returned for a file that is not a theme in a format gofi imports.
var errUnknownFormat = errors.New("not a gofi, Ghostty, base16 or base24 theme")

// importData reads a theme file in gofi TOML, Ghostty, base16, or base24.
//
// It tells them apart by what the file contains. It looks for TOML with a colors table, then a
// scheme's base00 slot, then Ghostty's background or palette.
//
// The theme takes the name the file gives. Without one it takes the file's name title-cased, which
// keeps its accents.
//
// Its ID is the name in lower-case ASCII, with each accented Latin letter spelled without its
// accent and dashes for what is not a letter or a digit. When that ID or the name is taken by a
// theme or a family, both take the first number from two that frees them.
//
// The theme is then checked against the contrast policy and an adjusted copy made.
//
// Parameters:
//   - fileName: the file's name, from which a theme without a name of its own takes its name.
//   - data: the file.
//   - taken: the themes there are, whose IDs and names the import must not take.
//
// Returns:
//   - *Imported: the theme, its adjusted copy, and what changed.
//   - error: a refusal of a file that is no theme it reads, or an error wrapping
//     [theme.ErrInvalidTheme].
func importData(fileName string, data []byte, taken []*theme.Theme) (*Imported, error) {
	th, format, err := parseAny(data)
	if err != nil {
		return nil, err
	}

	name := th.Name
	if name == "" {
		name = titleCase(strings.TrimSuffix(filepath.Base(fileName), filepath.Ext(fileName)))
	}

	th.ID, th.Name = freeID(taken, theme.Slug(name), name)

	adjusted, changes := theme.Adjust(th)

	return &Imported{
		Original: th, Adjusted: adjusted, Format: format, Adjustments: changes, Unmet: theme.Unmet(adjusted),
	}, nil
}

// ReadImport reads a theme file for import in gofi TOML, Ghostty, base16, or base24.
//
// The theme takes the name the file gives, or else the file's name title-cased. When its ID or its
// name is taken, both take the first number from two that frees them. The theme is then checked
// against the contrast policy and an adjusted copy made.
//
// Parameters:
//   - path: the file.
//   - taken: the themes there are.
//
// Returns:
//   - *Imported: the theme, its adjusted copy, and what changed.
//   - error: a failure for a file over 1 MiB, a refusal of a file that is no theme it reads, an
//     error wrapping [theme.ErrInvalidTheme], or the read failure.
func ReadImport(path string, taken []*theme.Theme) (*Imported, error) {
	data, err := theme.ReadCapped(path)
	if err != nil {
		return nil, err //nolint:wrapcheck // ReadCapped says the theme read failed.
	}

	imported, err := importData(path, data, taken)
	if err != nil {
		return nil, fmt.Errorf("import %s: %w", filepath.Base(path), err)
	}

	return imported, nil
}

// ReadTheme reads a theme file for import, with an ID and a name no theme of taken has. A path that
// starts with ~/ is in the user's home directory.
//
// Parameters:
//   - _: the context, which reading the file does not need.
//   - path: the file.
//   - taken: the themes there are.
//
// Returns:
//   - *Imported: the theme, its adjusted copy, and what changed.
//   - error: a refusal of a file that is no theme it reads, an error wrapping
//     [theme.ErrInvalidTheme], or the read failure.
func ReadTheme(_ context.Context, path string, taken []*theme.Theme) (*Imported, error) {
	expanded, err := theme.ExpandHome(path)
	if err != nil {
		return nil, err //nolint:wrapcheck // ExpandHome says it could not find the home directory.
	}

	return ReadImport(expanded, taken)
}

// parseAny reads a theme file in the first format its contents match.
//
// Parameters:
//   - data: the file.
//
// Returns:
//   - *theme.Theme: the theme, named as the file names it, or "" when it gives no name.
//   - string: the format.
//   - error: a refusal of a file that is no theme it reads, or an error wrapping
//     [theme.ErrInvalidTheme].
func parseAny(data []byte) (*theme.Theme, string, error) {
	if theme.HasColors(data) {
		th, err := theme.Parse(theme.FallbackID, data)
		if err != nil {
			return nil, "", err //nolint:wrapcheck // Parse's errors wrap ErrInvalidTheme and say what is wrong.
		}

		return th, formatGofi, nil
	}

	switch {
	case looksBase16(data):
		th, name, system, err := parseBase16(theme.FallbackID, data)
		if err != nil {
			return nil, "", err
		}

		th.Name = name

		format := formatBase16
		if system == systemBase24 {
			format = formatBase24
		}

		return th, format, nil
	case looksGhostty(data):
		th, err := parseGhostty(theme.FallbackID, "", data)
		if err != nil {
			return nil, "", err
		}

		return th, FormatGhostty, nil
	default:
		return nil, "", errUnknownFormat
	}
}

// freeID returns an ID and a name that no theme and no family has. Those are id and name as they
// are when both are free, or else both with the first number from two that frees them.
//
// Parameters:
//   - taken: the themes there are.
//   - id: the preferred ID.
//   - name: the preferred name.
//
// Returns:
//   - string: the ID.
//   - string: the name.
//
//nolint:nonamedreturns // Same-type returns need names.
func freeID(taken []*theme.Theme, id, name string) (freeID, freeName string) {
	freeID, freeName = id, name

	for n := firstSuffix; theme.Taken(taken, freeID, freeName); n++ {
		freeID, freeName = id+"-"+strconv.Itoa(n), name+" "+strconv.Itoa(n)
	}

	return freeID, freeName
}

// titleCase turns a file name into a theme name. It splits the name into words at "-", "_", ".",
// and spaces, and puts each word's first letter in capitals.
//
// Parameters:
//   - fileName: the file name without its extension, such as rose-pine-moon.
//
// Returns:
//   - string: the name, such as Rose Pine Moon.
func titleCase(fileName string) string {
	words := strings.FieldsFunc(fileName, func(r rune) bool {
		return r == '-' || r == '_' || r == '.' || unicode.IsSpace(r)
	})

	for i, word := range words {
		runes := []rune(word)

		runes[0] = unicode.ToUpper(runes[0])
		words[i] = string(runes)
	}

	return strings.Join(words, " ")
}
