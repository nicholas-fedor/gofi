// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// FuzzFit checks that Fit, FitTail, and Loop return no more cells than asked, and that no line of
// Wrap is wider than asked.
//
// Text that is not UTF-8 or has control characters is skipped, since the canvas replaces both. Wrap
// takes at least 2 cells, the width of a wide character. Loop is not checked for text whose start
// joins the character before it, such as text that starts with a combining accent.
//
// The seed corpus has plain text, wide characters, a combining accent, joined emoji, a zero-width
// space, and flags, which take two characters each.
func FuzzFit(f *testing.F) {
	for _, seed := range []string{
		"boards of canada", "夜に駆ける", "ab夜に駆ける", "한국어 노래", "Bjo\u0308rk", "👨‍👩‍👧 family", "\u200b", "🇩🇪🇯🇵🇩",
	} {
		f.Add(seed, uint8(6), 3)
	}

	f.Fuzz(func(t *testing.T, text string, most uint8, from int) {
		if len(text) > 1024 || !utf8.ValidString(text) || strings.ContainsFunc(text, unicode.IsControl) {
			return
		}

		width := int(most%40) + 1

		fitted := map[string]string{"Fit": Fit(text, width), "FitTail": FitTail(text, width)}
		if Width(" "+text) == 1+Width(text) && Width(text+text) == 2*Width(text) {
			fitted["Loop"] = Loop(text, from, width)
		}

		for name, got := range fitted {
			if Width(got) > width {
				t.Fatalf("%s(%q, %d) = %q, which is %d cells wide", name, text, width, got, Width(got))
			}
		}

		if width == 1 {
			return
		}

		for _, line := range Wrap(text, width) {
			if Width(line) > width {
				t.Fatalf("Wrap(%q, %d) gave %q, which is %d cells wide", text, width, line, Width(line))
			}
		}
	})
}
