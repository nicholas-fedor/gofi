// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package choose

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/signin"
)

// stepFlow is a sign-in whose next step is step, or whose wait holds until its context ends.
type stepFlow struct {
	// step is the next step, or nil to hold.
	step signin.Step
}

// Next hands out the step, or holds until ctx ends.
//
// Parameters:
//   - ctx: ends the wait.
//
// Returns:
//   - signin.Step: the step.
//   - error: the context's error.
func (f *stepFlow) Next(ctx context.Context) (signin.Step, error) {
	if f.step != nil {
		return f.step, nil
	}

	<-ctx.Done()

	return nil, ctx.Err()
}

// Close closes nothing.
//
// Returns:
//   - error: always nil.
func (*stepFlow) Close() error {
	return nil
}

// TestWait covers the wait for an approval. It gives the options the approval offers, or none for a
// step that offers none. A wait that runs out fails as an expired code.
//
// Each has the dialog that asked and the call's number.
func TestWait(t *testing.T) {
	t.Parallel()

	owner := new(int)
	offer := signin.Choose{Options: []string{"Den", "Attic"}, Pick: nil}

	msg, ok := Wait(t.Context(), &stepFlow{step: offer}, owner, 4)().(ApprovedMsg)
	require.True(t, ok)
	require.NoError(t, msg.Err)
	assert.Equal(t, offer.Options, msg.Choose.Options)

	got, gen := msg.Call()
	assert.Same(t, owner, got)
	assert.Equal(t, uint64(4), gen)

	msg, ok = Wait(t.Context(), &stepFlow{step: signin.Prompt{}}, owner, 4)().(ApprovedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, signin.ErrNeedsUser)

	ranOut, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()

	msg, ok = Wait(ranOut, &stepFlow{step: nil}, owner, 4)().(ApprovedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, signin.ErrCodeExpired)
}
