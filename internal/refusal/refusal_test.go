// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package refusal

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNew covers a refusal:
//   - its message.
//   - a match against its sentinel through a wrap.
//   - no match against another refusal.
//   - the mark a socket reads it by.
func TestNew(t *testing.T) {
	t.Parallel()

	taken := New("a playlist with that name already exists")

	assert.Equal(t, "a playlist with that name already exists", taken.Error())
	require.ErrorIs(t, fmt.Errorf("create playlist: %w", taken), taken)
	require.NotErrorIs(t, taken, New("no playlist with that name"))

	marked, ok := errors.AsType[interface {
		error
		Refusal()
	}](fmt.Errorf("wrapped: %w", taken))
	assert.True(t, ok)
	assert.Equal(t, taken, marked)
}
