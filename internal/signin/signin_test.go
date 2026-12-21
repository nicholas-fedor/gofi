// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// waiting is a step that waits on the user, which [Finish] cannot take.
type waiting struct{}

// stuck is a flow whose only step waits on the user, and which records being closed.
type stuck struct {
	// closed reports whether the flow was closed.
	closed bool
}

// errRefused is the error of a service that refuses a sign-in.
var errRefused = errors.New("refused")

// step marks waiting as a step.
func (waiting) step() {}

// Next hands out the waiting step.
//
// Returns:
//   - Step: the waiting step.
//   - error: nil.
func (*stuck) Next(context.Context) (Step, error) {
	return waiting{}, nil
}

// Close records the close.
//
// Returns:
//   - error: nil.
func (s *stuck) Close() error {
	s.closed = true

	return nil
}

// TestOnce covers a flow of one step. It signs in when the step is taken and hands out the result
// in Done, and refuses a second step.
func TestOnce(t *testing.T) {
	t.Parallel()

	calls := 0
	flow := Once(func(context.Context) (Result, error) {
		calls++

		return Result{Name: "Navidrome", Albums: UnknownCount}, nil
	})

	assert.Zero(t, calls, "nothing happens before the step is taken")

	step, err := flow.Next(t.Context())
	require.NoError(t, err)
	assert.Equal(t, Done{Result: Result{Name: "Navidrome", Albums: UnknownCount}}, step)

	_, err = flow.Next(t.Context())
	require.ErrorIs(t, err, ErrFlowDone)
	assert.Equal(t, 1, calls)
	require.NoError(t, flow.Close())
}

// TestFinish covers taking a flow to its result, a sign-in that fails, and a flow that waits on the
// user, each of which closes the flow.
func TestFinish(t *testing.T) {
	t.Parallel()

	found, err := Finish(t.Context(), Once(func(context.Context) (Result, error) {
		return Result{Summary: "Navidrome 0.58"}, nil
	}))
	require.NoError(t, err)
	assert.Equal(t, "Navidrome 0.58", found.Summary)

	_, err = Finish(t.Context(), Once(func(context.Context) (Result, error) { return Result{}, errRefused }))
	require.ErrorIs(t, err, errRefused)

	flow := &stuck{closed: false}

	_, err = Finish(t.Context(), flow)
	require.ErrorIs(t, err, ErrNeedsUser)
	assert.True(t, flow.closed, "the flow is closed")
}

// TestInputsHasSecret covers what counts as a secret given, which a field with a value does and no
// field or only empty ones do not.
func TestInputsHasSecret(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   Inputs
		want bool
	}{
		{name: "none", in: Inputs{Text: map[string]string{FieldUser: "nick"}, Secrets: nil}, want: false},
		{
			name: "empty", want: false,
			in: Inputs{Text: nil, Secrets: map[string]secrets.Secret{FieldPassword: {}}},
		},
		{
			name: "given", want: true,
			in: Inputs{Text: nil, Secrets: map[string]secrets.Secret{
				FieldPassword: {}, "apikey": secrets.New("key"),
			}},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, test.in.HasSecret())
		})
	}
}

// TestApprovalWait covers how long a sign-in waits for approval. It waits until the prompt expires,
// or five minutes for a prompt that gives no expiry.
func TestApprovalWait(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 10*time.Minute, ApprovalWait(&Prompt{Expires: 10 * time.Minute}))
	assert.Equal(t, defaultWait, ApprovalWait(&Prompt{Expires: 0}))
	assert.Equal(t, 5*time.Minute, defaultWait)
}

// TestExpired covers a wait for approval that ran out, which reads as an expired code, and one that
// ended any other way, which stays as it is.
func TestExpired(t *testing.T) {
	t.Parallel()

	ranOut, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()

	<-ranOut.Done()

	failure := errors.New("poll the link")
	require.ErrorIs(t, Expired(ranOut, failure), ErrCodeExpired)
	require.ErrorIs(t, Expired(ranOut, failure), failure)
	require.NoError(t, Expired(ranOut, nil))

	stopped, stop := context.WithCancel(t.Context())
	stop()

	assert.Same(t, failure, Expired(stopped, failure))
	assert.Same(t, failure, Expired(t.Context(), failure))
}
