// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestTitles covers Set never blocking, Next getting the latest of several titles, and Next
// ending with its context.
func TestTitles(t *testing.T) {
	t.Parallel()

	titles := NewTitles()
	titles.Set("a", "first")
	titles.Set("b", "second")

	ref, title, ok := titles.Next(t.Context())
	assert.True(t, ok)
	assert.Equal(t, "b", ref)
	assert.Equal(t, "second", title)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, _, ok = titles.Next(ctx)
	assert.False(t, ok)
}
