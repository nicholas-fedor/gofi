// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/signin"
)

// TestFinishing covers the work after an approval. It outlives the wait's cancellation and is
// bounded by its own deadline. It ends once released.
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

// TestApproved covers the step after a sign-in's approval: its result comes with a context that
// a cancel of the step's context leaves running, and a refused sign-in comes with neither.
func TestApproved(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	flow := signin.Once(func(context.Context) (signin.Result, error) { return signin.Result{Name: "den"}, nil })

	found, finishing, release, err := approved(ctx, flow)
	require.NoError(t, err)
	t.Cleanup(release)

	cancel()

	assert.Equal(t, "den", found.Name)
	require.NoError(t, finishing.Err(), "a cancel after the approval leaves the store running")

	refused := signin.Once(func(context.Context) (signin.Result, error) { return signin.Result{}, errRefused })

	_, finishing, release, err = approved(t.Context(), refused)
	require.ErrorIs(t, err, errRefused)
	assert.Nil(t, finishing)
	assert.Nil(t, release)
}
