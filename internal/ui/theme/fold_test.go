// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"regexp"
	"strconv"
	"testing"
	"unicode"

	"github.com/stretchr/testify/assert"
)

// asciiID matches an ID made only of the characters a folded ID holds, with no dash at either
// end and no two in a row.
var asciiID = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// TestIDOf covers names turned into IDs:
//   - accented Latin letters spelled without their accents.
//   - ligatures and letters of their own spelled out.
//   - a decomposed accent dropped with its letter kept.
//   - letters of other scripts dropped.
//   - runs of anything else turned into one dash and trimmed at either end.
//   - a name with nothing left giving the fallback ID.
func TestIDOf(t *testing.T) {
	t.Parallel()

	// tests lists each name with the ID it gives.
	tests := []struct {
		// name is the theme's name.
		name string
		// want is the ID.
		want string
	}{
		{name: "Rosé Pine Moon", want: "rose-pine-moon"},
		{name: "Rosé Pine Moon", want: "rose-pine-moon"},
		{name: "Cafés", want: "cafes"},
		{name: "  Tokyo -- Night! ", want: "tokyo-night"},
		{name: "One 2", want: "one-2"},
		{name: "Straße", want: "strasse"},
		{name: "Ærø Œuvre", want: "aero-oeuvre"},
		{name: "Þórsmörk", want: "thorsmork"},
		{name: "Łódź Ĳssel", want: "lodz-ijssel"},
		{name: "Über Ñandú", want: "uber-nandu"},
		{name: "Dark×Light", want: "dark-light"},
		{name: "Nº 5 µ", want: "no-5-u"},
		{name: "Ночь Night", want: "night"},
		{name: "Ночь", want: fallbackID},
		{name: "!!", want: fallbackID},
		{name: "", want: fallbackID},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := idOf(tt.name)
			assert.Equal(t, tt.want, got)
			assert.Regexp(t, asciiID, got)
		})
	}
}

// TestLatinFolds covers every code point of Latin-1 Supplement's printable half and Latin
// Extended-A. Each letter spells one to two lower-case ASCII letters. An upper-case letter
// spells what its lower-case letter does. The symbols and signs, which are not letters, spell
// nothing.
func TestLatinFolds(t *testing.T) {
	t.Parallel()

	letters := regexp.MustCompile(`^[a-z]{1,2}$`)

	for char := rune(foldStart); char < foldEnd; char++ {
		folded := foldRune(char)
		code := "U+" + strconv.FormatInt(int64(char), 16)

		if !unicode.IsLetter(char) {
			assert.Empty(t, folded, code)

			continue
		}

		assert.Regexp(t, letters, folded, code)

		lower := unicode.ToLower(char)
		if lower != char && lower >= foldStart && lower < foldEnd {
			assert.Equal(t, foldRune(lower), folded, code)
		}
	}
}

// TestFoldRune covers how each character spells:
//   - ASCII letters and digits are kept, upper-case ones in lower case.
//   - an ordinal indicator and the micro sign spell as letters.
//   - a symbol and the characters outside the table spell nothing.
func TestFoldRune(t *testing.T) {
	t.Parallel()

	for char, want := range map[rune]string{
		'a': "a", 'Z': "z", '7': "7", 'ª': "a", 'µ': "u", 'é': "e", 'Ÿ': "y", 'ſ': "s", '¢': "", 'ƀ': "",
		'Я': "", '٣': "",
	} {
		assert.Equal(t, want, foldRune(char), string(char))
	}
}
