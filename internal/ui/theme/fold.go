// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"strings"
	"unicode"
)

// The code points of Latin-1 Supplement and Latin Extended-A, whose letters a theme ID spells in
// ASCII.
const (
	// foldStart is the first code point of the range, U+00A0. It is the no-break space, where the
	// printable half of Latin-1 Supplement starts.
	foldStart = 0xA0
	// foldEnd is the code point after the range. Its last one is ſ, U+017F, where Latin
	// Extended-A ends.
	foldEnd = 0x180
)

// latinFolds spells each letter of Latin-1 Supplement and Latin Extended-A, U+00A0 to U+017F, in
// lower-case ASCII:
//   - a letter with a diacritic as its base letter.
//   - an ordinal indicator or the micro sign as the letter it is written as.
//   - a ligature or a letter of its own as the letters it is written with, such as ß as ss and
//     Þ as th.
//
// The symbols and signs of the range, which are not letters, spell nothing. A theme ID made of
// these letters reads the same on every file system, which an accented letter does not. macOS
// hands back file names with é split into e and a combining accent.
var latinFolds = [foldEnd - foldStart]string{
	// From U+00A0: symbols and signs, with the feminine ordinal ª at U+00AA.
	"", "", "", "", "", "", "", "", "", "", "a", "", "", "", "", "",
	// From U+00B0: symbols and signs, with the micro sign µ at U+00B5 and the masculine ordinal º
	// at U+00BA.
	"", "", "", "", "", "u", "", "", "", "", "o", "", "", "", "", "",
	// From U+00C0: À Á Â Ã Ä Å Æ Ç È É Ê Ë Ì Í Î Ï.
	"a", "a", "a", "a", "a", "a", "ae", "c", "e", "e", "e", "e", "i", "i", "i", "i",
	// From U+00D0: Ð Ñ Ò Ó Ô Õ Ö × Ø Ù Ú Û Ü Ý Þ ß.
	"d", "n", "o", "o", "o", "o", "o", "", "o", "u", "u", "u", "u", "y", "th", "ss",
	// From U+00E0: à á â ã ä å æ ç è é ê ë ì í î ï.
	"a", "a", "a", "a", "a", "a", "ae", "c", "e", "e", "e", "e", "i", "i", "i", "i",
	// From U+00F0: ð ñ ò ó ô õ ö ÷ ø ù ú û ü ý þ ÿ.
	"d", "n", "o", "o", "o", "o", "o", "", "o", "u", "u", "u", "u", "y", "th", "y",
	// From U+0100: Ā ā Ă ă Ą ą Ć ć Ĉ ĉ Ċ ċ Č č Ď ď.
	"a", "a", "a", "a", "a", "a", "c", "c", "c", "c", "c", "c", "c", "c", "d", "d",
	// From U+0110: Đ đ Ē ē Ĕ ĕ Ė ė Ę ę Ě ě Ĝ ĝ Ğ ğ.
	"d", "d", "e", "e", "e", "e", "e", "e", "e", "e", "e", "e", "g", "g", "g", "g",
	// From U+0120: Ġ ġ Ģ ģ Ĥ ĥ Ħ ħ Ĩ ĩ Ī ī Ĭ ĭ Į į.
	"g", "g", "g", "g", "h", "h", "h", "h", "i", "i", "i", "i", "i", "i", "i", "i",
	// From U+0130: İ ı Ĳ ĳ Ĵ ĵ Ķ ķ ĸ Ĺ ĺ Ļ ļ Ľ ľ Ŀ.
	"i", "i", "ij", "ij", "j", "j", "k", "k", "k", "l", "l", "l", "l", "l", "l", "l",
	// From U+0140: ŀ Ł ł Ń ń Ņ ņ Ň ň ŉ Ŋ ŋ Ō ō Ŏ ŏ.
	"l", "l", "l", "n", "n", "n", "n", "n", "n", "n", "ng", "ng", "o", "o", "o", "o",
	// From U+0150: Ő ő Œ œ Ŕ ŕ Ŗ ŗ Ř ř Ś ś Ŝ ŝ Ş ş.
	"o", "o", "oe", "oe", "r", "r", "r", "r", "r", "r", "s", "s", "s", "s", "s", "s",
	// From U+0160: Š š Ţ ţ Ť ť Ŧ ŧ Ũ ũ Ū ū Ŭ ŭ Ů ů.
	"s", "s", "t", "t", "t", "t", "t", "t", "u", "u", "u", "u", "u", "u", "u", "u",
	// From U+0170: Ű ű Ų ų Ŵ ŵ Ŷ ŷ Ÿ Ź ź Ż ż Ž ž ſ.
	"u", "u", "u", "u", "w", "w", "y", "y", "y", "z", "z", "z", "z", "z", "z", "s",
}

// idOf returns the ID a name gives, made only of a to z, 0 to 9 and dashes, so that it reads
// the same on every file system. The ID is the name in lower case, where:
//   - each letter of Latin-1 Supplement or Latin Extended-A that carries a diacritic or is a
//     ligature is spelled in ASCII, such as é as e and ß as ss.
//   - a dash takes the place of each run of what is neither a letter nor a digit, and none is
//     left at either end.
//   - a combining mark, as a decomposed é carries after its e, is dropped with the letter before
//     it kept.
//   - any other letter or digit is dropped, such as one of another script.
//
// Parameters:
//   - name: the name, such as Rosé Pine Moon.
//
// Returns:
//   - string: the ID, such as rose-pine-moon, or "theme" for a name that gives none.
func idOf(name string) string {
	var id strings.Builder

	dash := false

	for _, char := range name {
		switch {
		case unicode.Is(unicode.Mn, char):
			// A combining mark belongs to the letter before it.
		case unicode.IsLetter(char), unicode.IsDigit(char):
			folded := foldRune(char)
			if folded == "" {
				continue
			}

			if dash {
				_ = id.WriteByte('-')
			}

			_, _ = id.WriteString(folded)

			dash = false
		default:
			dash = id.Len() > 0
		}
	}

	if id.Len() == 0 {
		return fallbackID
	}

	return id.String()
}

// foldRune spells a letter or a digit in lower-case ASCII.
//
// Parameters:
//   - char: the letter or digit.
//
// Returns:
//   - string: the ASCII letter or digit itself, an upper-case one in lower case, a letter of
//     Latin-1 Supplement or Latin Extended-A spelled in ASCII, or "" for any other.
func foldRune(char rune) string {
	switch {
	case char >= 'a' && char <= 'z', char >= '0' && char <= '9':
		return string(char)
	case char >= 'A' && char <= 'Z':
		return string(char - 'A' + 'a')
	case char >= foldStart && char < foldEnd:
		return latinFolds[char-foldStart]
	default:
		return ""
	}
}
