// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestLinkFormLayout covers a link dialog's form sitting two rows below where a form starts,
// below its intro line, as the link boards draw it: two rows taller, its blank rows below the
// intro line two rows lower, the one below the top border where it was, and the row below the
// intro line among them.
func TestLinkFormLayout(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 13, linkFormHeight(1), "the Link ListenBrainz board")
	assert.Equal(t, 16, linkFormHeight(2), "the Link Last.fm board")
	assert.Equal(t, []int{9, 1, 8, 11, 3}, linkFormGaps(1), "the rows the board leaves blank")
	assert.Equal(t, scrobbleChangedMsg{}, scrobbleChanged()())
}
