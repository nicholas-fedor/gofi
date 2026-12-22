// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package code

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
)

// stubFlow is a sign-in that is never asked for a step, and records whether it closed.
type stubFlow struct {
	// closed reports whether the sign-in closed.
	closed bool
}

// Next hands out no step.
//
// Returns:
//   - signin.Step: always nil.
//   - error: always [signin.ErrNeedsUser].
func (*stubFlow) Next(context.Context) (signin.Step, error) {
	return nil, signin.ErrNeedsUser
}

// Close records that the sign-in closed.
//
// Returns:
//   - error: always nil.
func (f *stubFlow) Close() error {
	f.closed = true

	return nil
}

// TestWaitStart covers a code that expires.
//
// The wait has the sign-in and its code and counts the time left by its clock. The waiting line
// shows the countdown, and the code expires once the time is up.
func TestWaitStart(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.November, 18, 9, 0, 0, 0, time.UTC)
	wait := New(t.Context(), func() time.Time { return at })
	flow := &stubFlow{closed: false}

	ctx := wait.Start(flow, &signin.Prompt{Code: "K7Q4", Expires: 15 * time.Minute})
	require.NoError(t, ctx.Err())
	assert.True(t, wait.Waiting())
	assert.Equal(t, "K7Q4", wait.Code())
	assert.Same(t, flow, wait.Flow())
	assert.Equal(t, 15*time.Minute, wait.left())

	idle := form.Status{Text: "", Tone: form.ToneNone}
	assert.Equal(t, form.Status{Text: "Waiting · expires in 15:00", Tone: form.ToneBusy}, wait.Status(idle, "Waiting"))

	at = at.Add(15 * time.Minute)
	assert.True(t, wait.Expired())

	wait.Cancel()
	require.ErrorIs(t, ctx.Err(), context.Canceled)
	assert.False(t, wait.Waiting())
	assert.Equal(t, idle, wait.Status(idle, "Waiting"), "no countdown once the wait stopped")
	assert.Equal(t, "K7Q4", wait.Code(), "a canceled wait keeps its code")

	wait.Stop()
	assert.Empty(t, wait.Code())
	assert.Nil(t, wait.Flow())
	assert.Zero(t, wait.left())
	assert.False(t, wait.Expired())
	assert.False(t, flow.closed, "the call that waits closes the sign-in")
}

// TestWaitNoExpiry covers a code that has no expiry, which shows no countdown and never expires by
// the clock.
func TestWaitNoExpiry(t *testing.T) {
	t.Parallel()

	wait := New(t.Context(), func() time.Time { return time.Time{} })
	wait.Start(&stubFlow{closed: false}, &signin.Prompt{Code: "123456", Expires: 0})

	line := form.Status{Text: "Waiting", Tone: form.ToneBusy}
	assert.Equal(t, line, wait.Status(line, "Waiting"))
	assert.False(t, wait.Expired())
	assert.Zero(t, wait.left())
}

// TestWaitHold covers a sign-in that waits for the browser.
//
// The wait holds it with no code, waits until it is canceled, and lets go of it to the call that
// finishes it.
func TestWaitHold(t *testing.T) {
	t.Parallel()

	wait := New(t.Context(), time.Now)
	flow := &stubFlow{closed: false}

	wait.Hold(flow)
	assert.Empty(t, wait.Code())
	assert.False(t, wait.Waiting())

	ctx := wait.Await()
	assert.True(t, wait.Waiting())

	assert.Same(t, flow, wait.Take())
	assert.Nil(t, wait.Flow())

	wait.Stop()
	require.ErrorIs(t, ctx.Err(), context.Canceled)
}
