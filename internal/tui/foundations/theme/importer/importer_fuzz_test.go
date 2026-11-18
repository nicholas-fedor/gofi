// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package importer

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// FuzzImport feeds arbitrary bytes to the theme importer, as a downloaded theme file can hold.
// It checks that a theme it reads names a color for every token. The theme must encode to gofi
// TOML that reads back to the same theme, and go through the contrast checks and adjustments.
//
// The seed corpus holds every built-in theme encoded, a Ghostty theme, a Base16 scheme and a
// gofi theme with a color that does not parse.
func FuzzImport(f *testing.F) {
	themes, err := theme.Builtin()
	if err != nil {
		f.Fatal(err)
	}

	for _, th := range themes {
		f.Add(th.Encode())
	}

	f.Add([]byte("background = #1d2021\nforeground = #ebdbb2\npalette = 0=#282828\npalette = 1=#cc241d\n"))
	f.Add([]byte("scheme: \"Ocean\"\nbase00: \"2b303b\"\nbase05: \"c0c5ce\"\nbase08: \"bf616a\"\n"))
	f.Add([]byte("name = \"Bad\"\nappearance = \"dark\"\n[colors]\nbackground = \"#zzzzzz\"\n"))

	f.Fuzz(func(t *testing.T, data []byte) {
		th, _, err := parseAny(data)
		if err != nil {
			return
		}

		again, err := theme.Parse(th.ID, th.Encode())
		if err != nil {
			t.Fatalf("the encoded theme does not read back: %v\n%s", err, th.Encode())
		}

		if again.Name != th.Name || again.Appearance != th.Appearance {
			t.Fatalf("read back %q %v as %q %v", th.Name, th.Appearance, again.Name, again.Appearance)
		}

		for _, tok := range theme.Tokens() {
			if again.Color(tok) != th.Color(tok) {
				t.Fatalf("read %s back as %v, not %v", tok, again.Color(tok), th.Color(tok))
			}
		}

		// The theme read back names a color for every token, so it equals the theme read only
		// when that theme names one for every token too.
		if !assert.ObjectsAreEqual(again, th) {
			t.Fatalf("read a theme without a color for every token:\n%s", th.Encode())
		}

		adjusted, _ := theme.Adjust(th)
		_ = theme.Unmet(adjusted)
	})
}
