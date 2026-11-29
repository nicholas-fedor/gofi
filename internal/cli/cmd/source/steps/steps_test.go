// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package steps

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/signin"
)

// scriptedFlow is a sign-in that hands out its steps in turn. Then it fails with err, or blocks
// until its context ends when err is nil.
type scriptedFlow struct {
	// err is the failure after the steps, or nil to block.
	err error
	// steps are the steps, in order.
	steps []signin.Step
	// closed reports whether the flow was closed.
	closed bool
}

// errExpired is the failure of a scripted sign-in whose code expired, in the category every
// kind's expired code falls in.
var errExpired = signin.Failure("the code expired", signin.ErrCodeExpired)

// The scripted flow is a flow.
var _ signin.Flow = (*scriptedFlow)(nil)

// Next hands out the next step, then the failure, or blocks until ctx ends.
//
// Parameters:
//   - ctx: bounds the wait.
//
// Returns:
//   - signin.Step: the step.
//   - error: the failure, or the cause of ctx.
func (f *scriptedFlow) Next(ctx context.Context) (signin.Step, error) {
	if len(f.steps) > 0 {
		step := f.steps[0]
		f.steps = f.steps[1:]

		return step, nil
	}

	if f.err != nil {
		return nil, f.err
	}

	<-ctx.Done()

	return nil, context.Cause(ctx)
}

// Close records that the flow was closed.
//
// Returns:
//   - error: always nil.
func (f *scriptedFlow) Close() error {
	f.closed = true

	return nil
}

// TestStepperTake covers taking a sign-in's steps on the terminal:
//   - a prompt shows as the kind words it before the result.
//   - the only option of a choice is taken.
//   - several options fail with the kind's failure naming them.
//   - a code that expired and a wait that ran out read as not approved, whichever deadline the
//     wait ran out at.
//   - a failure passes through, and so does a canceled sign-in.
//
// The flow is closed each time, and the result goes on as a flow of its own.
func TestStepperTake(t *testing.T) {
	t.Parallel()

	picked := -1
	done := signin.Done{Result: signin.Result{Summary: "Done", Albums: signin.UnknownCount}}
	errSeveral := errors.New("several")
	one := signin.Choose{
		Several: errSeveral, Pick: func(index int) error { picked = index; return nil }, Options: []string{"Den"},
	}
	two := signin.Choose{Several: errSeveral, Pick: func(int) error { return nil }, Options: []string{"Den", "Attic"}}
	steps := Stepper{Prompt: func(prompt signin.Prompt) string { return "enter " + prompt.Code + "\n" }}
	opts := &Options{Ask: nil, Wait: 0}

	var out bytes.Buffer

	flow := &scriptedFlow{steps: []signin.Step{signin.Prompt{Code: "4821"}, one, done}}
	taken, err := steps.Take(t.Context(), &out, flow, opts)
	require.NoError(t, err)

	found, err := signin.Finish(t.Context(), taken)
	require.NoError(t, err)
	assert.Equal(t, "Done", found.Summary, "the result goes on to the accounts manager")
	assert.Equal(t, "enter 4821\n", out.String())
	assert.Zero(t, picked)
	assert.True(t, flow.closed)

	flow = &scriptedFlow{steps: []signin.Step{two}}
	_, err = steps.Take(t.Context(), &out, flow, opts)
	require.ErrorIs(t, err, errSeveral)
	require.EqualError(t, err, "several: Den, Attic")

	_, err = steps.Take(t.Context(), &out, &scriptedFlow{err: errExpired}, opts)
	require.ErrorIs(t, err, ErrNotApproved)

	_, err = steps.Take(t.Context(), &out, &scriptedFlow{}, &Options{Ask: nil, Wait: time.Millisecond})
	require.ErrorIs(t, err, ErrNotApproved)

	errRefused := errors.New("refused")
	_, err = steps.Take(t.Context(), &out, &scriptedFlow{err: errRefused}, opts)
	require.ErrorIs(t, err, errRefused)
	require.NotErrorIs(t, err, ErrNotApproved)

	bounded, cancel := context.WithTimeout(t.Context(), time.Millisecond)
	defer cancel()

	_, err = steps.Take(bounded, &out, &scriptedFlow{}, opts)
	require.ErrorIs(t, err, ErrNotApproved, "a deadline the caller set ends the wait as well")

	stopped, stop := context.WithCancel(t.Context())
	stop()

	_, err = steps.Take(stopped, &out, &scriptedFlow{}, opts)
	require.ErrorIs(t, err, context.Canceled)
	require.NotErrorIs(t, err, ErrNotApproved, "a canceled sign-in did not run out of time")

	unasked := signin.Choose{Several: nil, Pick: two.Pick, Options: two.Options}
	_, err = steps.Take(t.Context(), &out, &scriptedFlow{steps: []signin.Step{unasked}}, opts)
	require.ErrorIs(t, err, signin.ErrNeedsUser)
}

// TestStepperTakeWaits covers how long the wait after a prompt lasts: as long as the prompt's code
// stays valid, or five minutes for a prompt whose service names no expiry, as Jellyfin's Quick
// Connect does. Either wait that runs out reads as not approved.
func TestStepperTakeWaits(t *testing.T) {
	t.Parallel()

	steps := Stepper{Prompt: func(signin.Prompt) string { return "" }}
	opts := &Options{Ask: nil, Wait: 0}

	tests := []struct {
		name   string
		prompt signin.Prompt
		want   time.Duration
	}{
		{"expiry", signin.Prompt{Code: "4821", Expires: 15 * time.Minute}, 15 * time.Minute},
		{"default", signin.Prompt{Code: "4821", Expires: 0}, 5 * time.Minute},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				var out bytes.Buffer

				start := time.Now()

				_, err := steps.Take(t.Context(), &out, &scriptedFlow{steps: []signin.Step{tt.prompt}}, opts)
				require.ErrorIs(t, err, ErrNotApproved)
				assert.Equal(t, tt.want, time.Since(start))
			})
		})
	}
}
