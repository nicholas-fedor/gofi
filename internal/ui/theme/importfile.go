// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/pelletier/go-toml/v2"
)

// Imported is a theme file read for import: the theme as the file gives it, the copy that meets
// the contrast policy, and what changed.
type Imported struct {
	// Original is the theme as the file gives it.
	Original *Theme
	// Adjusted is the copy whose colors meet the contrast policy, as far as they can.
	Adjusted *Theme
	// Format is the file's format: gofi, Ghostty, base16 or base24.
	Format string
	// Adjustments are the colors Adjust changed.
	Adjustments []Adjustment
	// Unmet are the pairs that the adjusted copy still does not meet.
	Unmet []Rule
}

// The formats Import reads.
const (
	// FormatGofi is gofi's own TOML.
	FormatGofi = "gofi"
	// FormatGhostty is a Ghostty theme.
	FormatGhostty = "Ghostty"
	// FormatBase16 is a base16 scheme.
	FormatBase16 = "base16"
	// FormatBase24 is a base24 scheme.
	FormatBase24 = "base24"
	// fallbackID is the ID of a theme whose name gives none.
	fallbackID = "theme"
	// firstSuffix is the number a theme whose ID or name is taken first tries.
	firstSuffix = 2
)

// ErrUnknownFormat is returned for a file that is not a theme in a format Import reads.
var ErrUnknownFormat = errors.New("not a gofi, Ghostty, base16 or base24 theme")

// Import reads a theme file in gofi TOML, Ghostty, base16 or base24, told apart by what the file
// holds: TOML with a colors table, then a scheme's base00 slot, then Ghostty's background or
// palette. The theme takes the file's own name, gofi's name or the scheme's, or else the file's
// name title-cased. Its ID is the name in lower case with dashes for what is not a letter or a
// digit, and when that ID or the name is taken by a theme or a family, both take the first
// number from two that frees them. The theme is then checked against the contrast policy and
// an adjusted copy made.
//
// Parameters:
//   - fileName: the file's name, which names a theme that gives no name.
//   - data: the file.
//   - taken: the themes there are, whose IDs and names the import must not take.
//
// Returns:
//   - *Imported: the theme, its adjusted copy and what changed.
//   - error: [ErrUnknownFormat], or an error wrapping [ErrInvalidTheme].
func Import(fileName string, data []byte, taken []*Theme) (*Imported, error) {
	th, format, err := parseAny(data)
	if err != nil {
		return nil, err
	}

	name := th.Name
	if name == "" {
		name = titleCase(strings.TrimSuffix(filepath.Base(fileName), filepath.Ext(fileName)))
	}

	th.ID, th.Name = freeID(taken, idOf(name), name)

	adjusted, changes := Adjust(th)

	return &Imported{
		Original: th, Adjusted: adjusted, Format: format, Adjustments: changes, Unmet: Unmet(adjusted),
	}, nil
}

// parseAny reads data in the first format it holds.
//
// Parameters:
//   - data: the file.
//
// Returns:
//   - *Theme: the theme, named as the file names it, or "" when it gives no name.
//   - string: the format.
//   - error: [ErrUnknownFormat], or an error wrapping [ErrInvalidTheme].
func parseAny(data []byte) (*Theme, string, error) {
	var gofi file

	if toml.Unmarshal(data, &gofi) == nil && len(gofi.Colors) > 0 {
		th, err := Parse(fallbackID, data)
		if err != nil {
			return nil, "", err
		}

		return th, FormatGofi, nil
	}

	switch {
	case looksBase16(data):
		th, name, system, err := ParseBase16(fallbackID, data)
		if err != nil {
			return nil, "", err
		}

		th.Name = name

		format := FormatBase16
		if system == systemBase24 {
			format = FormatBase24
		}

		return th, format, nil
	case looksGhostty(data):
		th, err := ParseGhostty(fallbackID, "", data)
		if err != nil {
			return nil, "", err
		}

		return th, FormatGhostty, nil
	default:
		return nil, "", ErrUnknownFormat
	}
}

// freeID returns an ID and a name that no theme and no family has: id and name as they are when
// both are free, or else both with the first number from two that frees them.
//
// Parameters:
//   - taken: the themes there are.
//   - id: the ID wanted.
//   - name: the name wanted.
//
// Returns:
//   - string: the ID.
//   - string: the name.
//
//nolint:nonamedreturns // Same-type returns need names.
func freeID(taken []*Theme, id, name string) (freeID, freeName string) {
	ids := make([]string, 0, len(taken)+len(Families())+1)
	names := make([]string, 0, len(taken)+len(Families()))

	ids = append(ids, TerminalID)

	for _, th := range taken {
		ids, names = append(ids, th.ID), append(names, strings.ToLower(th.Name))
	}

	for _, family := range Families() {
		ids, names = append(ids, family.ID), append(names, strings.ToLower(family.Name))
	}

	freeID, freeName = id, name

	for n := firstSuffix; slices.Contains(ids, freeID) || slices.Contains(names, strings.ToLower(freeName)); n++ {
		freeID, freeName = id+"-"+strconv.Itoa(n), name+" "+strconv.Itoa(n)
	}

	return freeID, freeName
}

// idOf returns the ID a name gives: the name in lower case, with a dash in place of each run of
// what is not a letter or a digit, and none at either end.
//
// Parameters:
//   - name: the name.
//
// Returns:
//   - string: the ID, or "theme" for a name with no letter or digit.
func idOf(name string) string {
	words := strings.FieldsFunc(strings.ToLower(name), func(char rune) bool {
		return !unicode.IsLetter(char) && !unicode.IsDigit(char)
	})

	if len(words) == 0 {
		return fallbackID
	}

	return strings.Join(words, "-")
}

// titleCase turns a file name into a theme name: its words, split at dashes, underscores, dots
// and spaces, each with its first letter in capitals.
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
