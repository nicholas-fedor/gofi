// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package details

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// TestSpec covers the spec opening the dialog for a details ask and no other message.
func TestSpec(t *testing.T) {
	t.Parallel()

	spec := Spec()

	opened, cmd, ok := spec.Open(nil, boardAsk())
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.IsType(t, &detailsDialog{}, opened)

	_, _, ok = spec.Open(nil, ask.StopMsg{})
	assert.False(t, ok)
}
