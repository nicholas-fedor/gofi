// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"strings"
	"testing"
)

// maxFuzzLyrics is the largest text the fuzz target for lyrics reads. A larger one only slows
// the fuzzer down.
const maxFuzzLyrics = 1 << 16

// FuzzLRC feeds arbitrary text to the lyrics parser.
//
// It checks that synced lyrics come in time order and start no earlier than the track. It checks
// that lyrics that are not synced have no times and neither start nor end with a blank line. It
// also checks that a line contains no line break, and no space at either end.
//
// The seed corpus is a synced file with tags, an offset, and word stamps, plain lyrics with section
// names, and stamps that are almost valid.
func FuzzLRC(f *testing.F) {
	f.Add("[ar:Portishead]\n[offset:+200]\n[00:01.50][00:30.00]Roads\n[00:02.00]<00:02.00>Oh <00:02.50>can't\n")
	f.Add("[Chorus]\nLet us have peace\n\nLet us have life\n")
	f.Add("[1:60.00]x\n[00:01.]y\n[00:01:5]z\r\n\ufeff[offset:-99999]")

	f.Fuzz(func(t *testing.T, text string) {
		if len(text) > maxFuzzLyrics {
			return
		}

		got := ParseLyrics(text)

		for i, line := range got.Lines {
			if strings.ContainsAny(line.Text, "\r\n") || strings.TrimSpace(line.Text) != line.Text {
				t.Fatalf("line %d holds a break or an edge space: %q", i, line.Text)
			}

			switch {
			case !got.Synced && line.Start != 0:
				t.Fatalf("line %d of plain lyrics starts at %v", i, line.Start)
			case got.Synced && line.Start < 0:
				t.Fatalf("line %d starts before the track: %v", i, line.Start)
			case got.Synced && i > 0 && line.Start < got.Lines[i-1].Start:
				t.Fatalf("line %d starts before the line ahead of it", i)
			default:
			}
		}

		if !got.Synced && len(got.Lines) > 0 && (got.Lines[0].Text == "" || got.Lines[len(got.Lines)-1].Text == "") {
			t.Fatalf("plain lyrics start or end with a blank line: %q", got.Lines)
		}
	})
}
