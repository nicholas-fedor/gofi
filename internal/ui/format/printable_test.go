// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestPrintable covers text from a tag made safe to show: an OSC 52 clipboard write, a C1
// control, DEL and a bidirectional override lose their power, a byte that is not UTF-8 becomes
// U+FFFD, and the control characters the caller keeps stay.
func TestPrintable(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		text, keep, want string
	}{
		"plain":         {text: "Dissolved Girl", keep: "", want: "Dissolved Girl"},
		"clipboard":     {text: "Angel\a\x1b]52;c;Y2F0\a", keep: "", want: "Angel  ]52;c;Y2F0 "},
		"c1 and delete": {text: "a\u009bb\x7fc", keep: "", want: "a b c"},
		"bidi override": {text: "exe.\u202egpj", keep: "", want: "exe.gpj"},
		"not utf-8":     {text: "caf\xe9", keep: "", want: "caf\ufffd"},
		"kept newline":  {text: "one\ntwo\tthree", keep: "\n", want: "one\ntwo three"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, Printable(tc.text, tc.keep))
		})
	}
}
