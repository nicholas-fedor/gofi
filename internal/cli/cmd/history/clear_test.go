// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestClearAsks covers the question history clear asks:
//   - it counts the plays.
//   - no keeps them.
//   - a confirmation that fails stops the clear.
//   - yes clears them.
func TestClearAsks(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()
	played(t, data, 1)

	var (
		out   bytes.Buffer
		asked string
	)

	require.NoError(t, clearHistory(ctx, &out, data, func(_ context.Context, question string) (bool, error) {
		asked = question

		return false, nil
	}))
	assert.Equal(t, "Clear the history of 1 play? [y/N] ", asked)
	assert.Equal(t, "Kept the history.\n", out.String())

	err := clearHistory(ctx, &out, data, func(context.Context, string) (bool, error) { return false, errFull })
	require.ErrorIs(t, err, errFull)

	out.Reset()
	require.NoError(t, clearHistory(ctx, &out, data, func(context.Context, string) (bool, error) { return true, nil }))
	assert.Equal(t, "Cleared 1 play.\n", out.String())

	out.Reset()
	require.NoError(t, clearHistory(ctx, &out, data, func(context.Context, string) (bool, error) { return true, nil }))
	assert.Equal(t, "The history is empty.\n", out.String())
}
