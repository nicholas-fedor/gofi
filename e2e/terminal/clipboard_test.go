// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package terminal

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLastClipboard covers reading what gofi put on the clipboard from its raw output:
//   - the last OSC 52 sequence wins, ended by BEL or by ST.
//   - output with no OSC 52 sequence fails as no clipboard set.
//   - text that is no base64 fails to decode.
func TestLastClipboard(t *testing.T) {
	t.Parallel()

	raw := "\x1b[?1049h" + ansi.SetSystemClipboard("first") + " gofi › Sources " +
		"\x1b]52;c;" + "c2Vjb25k" + "\x1b\\"

	text, err := lastClipboard(raw)
	require.NoError(t, err)
	assert.Equal(t, "second", text, "the last sequence wins")

	text, err = lastClipboard(ansi.SetSystemClipboard("https://secure.soundcloud.com/authorize?state=x"))
	require.NoError(t, err)
	assert.Equal(t, "https://secure.soundcloud.com/authorize?state=x", text)

	_, err = lastClipboard(" gofi › Albums ")
	require.ErrorIs(t, err, errNoClipboard)

	_, err = lastClipboard("\x1b]52;c;@@@\x07")
	require.ErrorIs(t, err, errNoClipboard, "a sequence with no base64 is no clipboard")

	_, err = lastClipboard("\x1b]52;c;abc\x07")
	require.Error(t, err)
	assert.NotErrorIs(t, err, errNoClipboard, "text that is no base64 fails to decode")
}
