// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ask

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ctxKey keys the value that tells the test's context apart.
type ctxKey struct{}

// TestUnder covers work running under the context Under was given, only once its command runs,
// and delivering the work's message.
func TestUnder(t *testing.T) {
	t.Parallel()

	ctx := context.WithValue(t.Context(), ctxKey{}, "root")
	ran := false

	cmd := Under(ctx)(func(got context.Context) tea.Msg {
		ran = true

		return got.Value(ctxKey{})
	})
	require.NotNil(t, cmd)
	assert.False(t, ran, "the work waits for its command")
	assert.Equal(t, "root", cmd())
	assert.True(t, ran)
}
