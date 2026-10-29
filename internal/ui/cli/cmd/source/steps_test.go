// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"context"
	"errors"
	"testing"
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
//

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
//   - a code that expired and a wait that ran out read as not approved.
//   - a failure passes through.
//
// The flow is closed each time.
func TestStepperTake(t *testing.T) {
	t.Parallel()

	picked := -1
	done := signin.Done{Result: signin.Result{Summary: "Done", Albums: signin.UnknownCount}}
	one := signin.Choose{Pick: func(index int) error { picked = index; return nil }, Options: []string{"Den"}}
	two := signin.Choose{Pick: func(int) error { return nil }, Options: []string{"Den", "Attic"}}
	errSeveral := errors.New("several")
	steps := stepper{
		prompt: func(prompt signin.Prompt) string { return "enter " + prompt.Code + "\n" }, several: errSeveral,
		wait: time.Minute,
	}
	opts := &options{Wait: 0}

	var out bytes.Buffer

	flow := &scriptedFlow{steps: []signin.Step{signin.Prompt{Code: "4821"}, one, done}}
	found, err := steps.take(t.Context(), &out, flow, opts)
	require.NoError(t, err)
	assert.Equal(t, "Done", found.Summary)
	assert.Equal(t, "enter 4821\n", out.String())
	assert.Zero(t, picked)
	assert.True(t, flow.closed)

	flow = &scriptedFlow{steps: []signin.Step{two}}
	_, err = steps.take(t.Context(), &out, flow, opts)
	require.ErrorIs(t, err, errSeveral)
	require.ErrorContains(t, err, "Den, Attic")

	_, err = steps.take(t.Context(), &out, &scriptedFlow{err: errExpired}, opts)
	require.ErrorIs(t, err, errNotApproved)

	_, err = steps.take(t.Context(), &out, &scriptedFlow{}, &options{Wait: time.Millisecond})
	require.ErrorIs(t, err, errNotApproved)

	errRefused := errors.New("refused")
	_, err = steps.take(t.Context(), &out, &scriptedFlow{err: errRefused}, opts)
	require.ErrorIs(t, err, errRefused)

	unasked := stepper{prompt: nil, several: nil, wait: 0}
	_, err = unasked.take(t.Context(), &out, &scriptedFlow{steps: []signin.Step{two}}, opts)
	require.ErrorIs(t, err, signin.ErrNeedsUser)
}

// TestMethodOf covers finding a kind's method by its name, and a name no method has.
func TestMethodOf(t *testing.T) {
	t.Parallel()

	methods := []signin.Method{{Name: "password", Label: "Password"}, {Name: "api-key", Label: "API key"}}

	found, err := methodOf(methods, "api-key")
	require.NoError(t, err)
	assert.Equal(t, "API key", found.Label)

	_, err = methodOf(methods, "nothing")
	require.ErrorIs(t, err, signin.ErrUnknownMethod)
}
