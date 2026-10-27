// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// Sign-in timing of the servers the user approves gofi on: Jellyfin's Quick Connect and Plex.
const (
	// defaultPoll is how often the sign-in checks for approval.
	defaultPoll = time.Second
	// defaultWait is how long the sign-in waits for approval.
	defaultWait = 5 * time.Minute
)

// errNotApproved is returned when the user did not approve a sign-in in time.
var errNotApproved = errors.New("the sign-in was not approved in time, run the command again")

// askClient asks on the terminal for the client ID and client secret of the user's own app, which
// a SoundCloud source and a YouTube source's Google account sign in through.
//
// Parameters:
//   - ctx: bounds the questions.
//   - opts: the prompt.
//
// Returns:
//   - id: the client ID.
//   - secret: the client secret.
//   - err: the prompt's failure.
//
//nolint:nonamedreturns // Same-type returns need names.
func askClient(ctx context.Context, opts *options) (id, secret secrets.Secret, err error) {
	id, err = opts.Ask("Client ID: ")(ctx)
	if err != nil {
		return secrets.Secret{}, secrets.Secret{}, fmt.Errorf("ask for the client ID: %w", err)
	}

	secret, err = opts.Ask("Client secret: ")(ctx)
	if err != nil {
		return secrets.Secret{}, secrets.Secret{}, fmt.Errorf("ask for the client secret: %w", err)
	}

	return id, secret, nil
}

// signInSteps takes a sign-in's steps on the terminal until it is done: each code the sign-in
// asks the user to enter is shown through prompt, and the step that follows waits for the user's
// approval. The steps stop once wait has passed, five minutes when it is 0. The sign-in is
// closed as it ends.
//
// Parameters:
//   - ctx: bounds the steps.
//   - out: where the codes are shown.
//   - flow: the sign-in.
//   - prompt: the text that shows a code, with a %s verb for the code.
//   - wait: how long the steps may take, or 0 for five minutes.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: errNotApproved when the wait ran out, the output failure, [signin.ErrNeedsUser] for
//     a step the terminal cannot take, or the sign-in's failure.
func signInSteps(
	ctx context.Context, out io.Writer, flow signin.Flow, prompt string, wait time.Duration,
) (signin.Result, error) {
	defer func() { _ = flow.Close() }()

	waitCtx, cancel := context.WithTimeout(ctx, cmp.Or(wait, defaultWait))
	defer cancel()

	for {
		step, err := flow.Next(waitCtx)
		if err != nil {
			if ctx.Err() == nil && waitCtx.Err() != nil {
				return signin.Result{}, errNotApproved
			}

			return signin.Result{}, err //nolint:wrapcheck // The caller names the source.
		}

		switch step := step.(type) {
		case signin.Done:
			return step.Result, nil
		case signin.Prompt:
			err = output.Line(out, prompt, step.Code)
			if err != nil {
				return signin.Result{}, err
			}
		default:
			return signin.Result{}, signin.ErrNeedsUser
		}
	}
}
