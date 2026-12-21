// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package feed

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
)

// TestCleanText covers making a feed's text safe:
//   - control characters and escapes become blanks.
//   - runs of blanks join.
//   - invalid UTF-8 goes.
//   - long text is cut between runes.
func TestCleanText(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "a b [2J c", cleanText("a\tb\x1b[2J\n\n c", 100))
	assert.Equal(t, "ok", cleanText("o\xffk", 100))
	assert.Equal(t, "zero width", cleanText("\uFEFFzero width", 100))
	assert.Empty(t, cleanText(" \x00 ", 100))

	cut := cleanText(strings.Repeat("é", 10), 5)
	assert.True(t, utf8.ValidString(cut))
	assert.Equal(t, "éé", cut)
}

// TestPlainText covers turning a description's HTML into text:
//   - tags drop.
//   - block elements separate words.
//   - entities decode.
//   - comments and scripts' markup go.
//   - the text is bounded.
func TestPlainText(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "One. Two & three", plainText("<p>One.</p><p>Two &amp; <i>three</i></p>", 100))
	assert.Equal(t, "a b", plainText("a<br>b<!-- hidden -->", 100))
	assert.Equal(t, "plain", plainText("plain", 100))
	bounded := plainText(strings.Repeat("<p>word</p>", 1000), 50)
	assert.NotEmpty(t, bounded)
	assert.LessOrEqual(t, len(bounded), 50)
}

// TestCleanURL covers keeping a feed's addresses. Those of http and https stay, and others and
// overlong ones go.
func TestCleanURL(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "https://cdn.example/a.mp3", cleanURL(" https://cdn.example/a.mp3 "))
	assert.Empty(t, cleanURL("javascript:alert(1)"))
	assert.Empty(t, cleanURL("https://cdn.example/"+strings.Repeat("a", maxURL)))
}
