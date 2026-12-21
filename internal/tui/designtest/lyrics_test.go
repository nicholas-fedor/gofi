// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBoardLyrics covers the board's lyrics. They are synced and in time order. At the boards'
// position of 2:07, the line the board highlights is sung.
func TestBoardLyrics(t *testing.T) {
	t.Parallel()

	lyrics := BoardLyrics()
	require.True(t, lyrics.Synced)

	for i := 1; i < len(lyrics.Lines); i++ {
		assert.Less(t, lyrics.Lines[i-1].Start, lyrics.Lines[i].Start, "line %d", i)
	}

	sung := lyrics.LineAt(2*time.Minute + 7*time.Second)
	require.GreaterOrEqual(t, sung, 0)
	assert.Equal(t, "Hold still, the night is listening", lyrics.Lines[sung].Text)
}
