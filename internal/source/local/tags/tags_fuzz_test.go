// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"strconv"
	"strings"
	"testing"
)

// FuzzLeadingNumber checks that a track or disc number parsed from a raw tag is never negative, and
// that a number it finds is the one the text gives before any slash.
//
// The seed corpus contains plain numbers, the "1/11" form with spaces, negative and huge numbers, a
// slash alone, and empty text.
func FuzzLeadingNumber(f *testing.F) {
	for _, seed := range []string{"7", " 1 / 11", "-3/10", "99999999999999999999", "/", "", "0x1f", "+5"} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, text string) {
		n := leadingNumber(text)
		if n < 0 {
			t.Fatalf("parsed %q as %d", text, n)
		}

		if n == 0 {
			return
		}

		before, _, _ := strings.Cut(strings.TrimSpace(text), "/")

		want, err := strconv.Atoi(strings.TrimSpace(before))
		if err != nil || want != n {
			t.Fatalf("parsed %q as %d", text, n)
		}
	})
}
