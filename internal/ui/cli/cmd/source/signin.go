// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// terminalSteps is how the terminal takes a sign-in's steps.
type terminalSteps struct {
	// prompt returns the text that shows a prompt to the user.
	prompt func(prompt signin.Prompt) string
	// several is the failure for a choice of several options, which the terminal does not ask
	// about, or nil for [signin.ErrNeedsUser].
	several error
	// wait is how long the steps may take, or 0 for five minutes.
	wait time.Duration
}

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

// choose takes the only option of a choice, which the terminal does not ask about.
//
// Parameters:
//   - choice: the choice.
//
// Returns:
//   - error: several with the options' names for a choice of several, [signin.ErrNeedsUser]
//     when several is nil, or the pick's failure.
func (s *terminalSteps) choose(choice *signin.Choose) error {
	switch {
	case len(choice.Options) == 1:
		return choice.Pick(0) //nolint:wrapcheck // The sign-in's failure says what failed.
	case s.several != nil:
		return fmt.Errorf("%w: %s", s.several, strings.Join(choice.Options, ", "))
	default:
		return signin.ErrNeedsUser
	}
}

// take takes a sign-in's steps on the terminal until it is done: each prompt shows, the step
// that follows it waits for the user's approval, and a choice of one option takes it. The steps
// stop once the wait has passed. The sign-in is closed as it ends.
//
// Parameters:
//   - ctx: bounds the steps.
//   - out: where the prompts show.
//   - flow: the sign-in.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: errNotApproved when the wait ran out, the output failure, several for a choice of
//     several options, [signin.ErrNeedsUser] for a step the terminal cannot take, or the
//     sign-in's failure.
func (s *terminalSteps) take(ctx context.Context, out io.Writer, flow signin.Flow) (signin.Result, error) {
	defer func() { _ = flow.Close() }()

	waitCtx, cancel := context.WithTimeout(ctx, cmp.Or(s.wait, defaultWait))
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
			err = output.Line(out, "%s", s.prompt(step))
		case signin.Choose:
			err = s.choose(&step)
		default:
			err = signin.ErrNeedsUser
		}

		if err != nil {
			return signin.Result{}, err
		}
	}
}
