// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFinishing covers the work after an approval outliving the wait's cancellation, bounded by
// its own deadline, and ending once released.
func TestFinishing(t *testing.T) {
	t.Parallel()

	wait, stop := context.WithCancel(t.Context())
	stop()

	ctx, cancel := Finishing(wait)

	require.NoError(t, ctx.Err(), "a canceled wait leaves the work running")

	deadline, ok := ctx.Deadline()
	require.True(t, ok)
	assert.WithinDuration(t, time.Now().Add(finishTimeout), deadline, time.Minute)

	cancel()
	assert.ErrorIs(t, ctx.Err(), context.Canceled)
}
