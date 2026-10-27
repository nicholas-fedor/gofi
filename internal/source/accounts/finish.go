// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"time"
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
