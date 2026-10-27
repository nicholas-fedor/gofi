// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/signin"
)

// Timing of the sign-ins.
const (
	// SignInPoll is how often a sign-in checks for the user's approval.
	SignInPoll = time.Second
	// finishTimeout bounds the work that follows a sign-in's approval, which a cancel no longer
	// stops.
	finishTimeout = 2 * time.Minute
)

// Finishing returns the context of the work that follows a sign-in's approval, such as adding
// the account it approved: ctx without its cancellation, so a cancel that lands once the user
// approved leaves no half-made account, bounded by two minutes.
//
// Parameters:
//   - ctx: the wait's context.
//
// Returns:
//   - [context.Context]: the context.
//   - [context.CancelFunc]: releases it.
func Finishing(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), finishTimeout)
}

// approved takes the last step of a flow the user was shown the prompts of, such as a wait for
// the user's approval, then returns a context for storing what it found that a cancel of ctx
// does not end, so a sign-in the user approved is kept even when the dialog that asked closes.
//
// Parameters:
//   - ctx: bounds the step.
//   - flow: the sign-in, which approved closes.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - [context.Context]: the context for the store, which ends two minutes after the step at most.
//   - [context.CancelFunc]: releases the context, or nil on a failure.
//   - error: the sign-in's failure.
func approved(ctx context.Context, flow signin.Flow) (signin.Result, context.Context, context.CancelFunc, error) {
	found, err := signin.Finish(ctx, flow)
	if err != nil {
		return signin.Result{}, nil, nil, err //nolint:wrapcheck // The sign-in's failure says what failed.
	}

	finishing, cancel := Finishing(ctx)

	return found, finishing, cancel, nil
}
