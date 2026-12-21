// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestParseAttributes covers attribute lists: plain and quoted values, a comma inside quotes,
// blanks around names, a pair without an equals sign, and an unterminated quote.
func TestParseAttributes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// list is the attribute list.
		list string
		// want is the parsed attributes.
		want Attributes
	}{
		{
			name: "plain and quoted",
			list: `BANDWIDTH=96000,CODECS="mp4a.40.2,avc1.4d401f",AUDIO="aac"`,
			want: Attributes{"BANDWIDTH": "96000", "CODECS": "mp4a.40.2,avc1.4d401f", "AUDIO": "aac"},
		},
		{
			name: "blanks around names",
			list: ` TYPE=AUDIO, DEFAULT=YES`,
			want: Attributes{"TYPE": "AUDIO", "DEFAULT": "YES"},
		},
		{name: "no equals sign", list: `NONE`, want: Attributes{}},
		{name: "empty", list: ``, want: Attributes{}},
		{name: "unterminated quote", list: `URI="seg.ts`, want: Attributes{"URI": "seg.ts"}},
		{name: "repeated name", list: `A=1,A=2`, want: Attributes{"A": "2"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, ParseAttributes(tt.list))
		})
	}
}

// TestAttributesInteger covers reading an integer attribute: a number, a missing one, one that does
// not parse, and a negative one.
func TestAttributesInteger(t *testing.T) {
	t.Parallel()

	attrs := ParseAttributes(`BANDWIDTH=128000,BAD=12x,NEG=-5`)

	assert.Equal(t, int64(128000), attrs.integer("BANDWIDTH"))
	assert.Zero(t, attrs.integer("MISSING"))
	assert.Zero(t, attrs.integer("BAD"))
	assert.Zero(t, attrs.integer("NEG"))
}
