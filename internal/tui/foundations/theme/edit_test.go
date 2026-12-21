// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"regexp"
	"strconv"
	"testing"
	"unicode"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSlug covers a theme name turning into the ID an import gives it.
func TestSlug(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "gofi-dark-copy", Slug("gofi Dark copy"))
	assert.Equal(t, "rose-pine-moon", Slug("Rosé Pine Moon"))
	assert.Equal(t, FallbackID, Slug("!!"))
}

// TestTaken covers the IDs and the names that a new theme must not take. Those are a theme's ID and
// its name in any case, a family's ID and name, and the Terminal theme's ID. A free ID and name
// pass.
func TestTaken(t *testing.T) {
	t.Parallel()

	themes := builtins(t)

	// tests lists IDs and names and whether they are taken.
	tests := []struct {
		name  string
		id    string
		title string
		taken bool
	}{
		{"free", "dusk", "Dusk", false},
		{"theme id", "gofi-dark", "Dusk", true},
		{"theme name in any case", "dusk", "GOFI DARK", true},
		{"family id", "catppuccin", "Dusk", true},
		{"family name", "dusk", "Catppuccin", true},
		{"terminal id", terminalID, "Dusk", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.taken, Taken(themes, tt.id, tt.title))
		})
	}
}

// TestIsBuiltin covers the generated themes and the Terminal theme being built in, and any other ID
// not.
func TestIsBuiltin(t *testing.T) {
	t.Parallel()

	assert.True(t, IsBuiltin("gofi-dark"))
	assert.True(t, IsBuiltin("rose-pine-moon"))
	assert.True(t, IsBuiltin(terminalID))
	assert.False(t, IsBuiltin("gofi-dark-copy"))
	assert.False(t, IsBuiltin("gofi"))
}

// TestValue covers a token's color as a theme file gives it, which is a fixed color, an ANSI color,
// or the terminal's default.
func TestValue(t *testing.T) {
	t.Parallel()

	dark, err := Resolve(builtins(t), "gofi-dark", Dark)
	require.NoError(t, err)
	assert.Equal(t, "#61E0EE", dark.Value(Accent))

	term := Terminal()
	assert.Equal(t, "cyan", term.Value(Accent))
	assert.Equal(t, "default", term.Value(Background))
}

// TestShortfall covers a pair the theme does not meet, with its ratio cut to a tenth and its least
// ratio as the policy gives it. A pair with a color the terminal sets is named alone.
func TestShortfall(t *testing.T) {
	t.Parallel()

	th := changed(t, "gofi-dark", map[Token]string{Accent: "#33464D", Text: "cyan"})

	assert.Equal(t, "accent on bg 1.8 < 4.5:1", Shortfall(th, Rule{FG: Accent, BG: Background, Min: dimMin}))
	assert.Equal(t, "text on bg", Shortfall(th, Rule{FG: Text, BG: Background, Min: textMin}))
	assert.Equal(t, []Rule{{FG: Accent, BG: Background, Min: dimMin}, {FG: AccentFg, BG: Accent, Min: dimMin}},
		Unmet(th), "the board's accent leaves the buttons' text hard to read too")
}

// asciiID matches an ID made only of a to z, 0 to 9, and dashes, with no dash at either end and no
// two in a row.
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
		{name: "Ночь", want: FallbackID},
		{name: "!!", want: FallbackID},
		{name: "", want: FallbackID},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := Slug(tt.name)
			assert.Equal(t, tt.want, got)
			assert.Regexp(t, asciiID, got)
		})
	}
}

// TestLatinFolds covers each code point of Latin-1 Supplement's printable half and Latin
// Extended-A, whose letters each spell one to two lower-case ASCII letters. An upper-case letter
// spells what its lower-case letter does. The symbols and signs spell nothing because they are not
// letters.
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
//   - ASCII letters and digits are kept, with upper-case letters in lower case.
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
