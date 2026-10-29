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

// stepper is how the terminal takes the steps of one kind's sign-in.
type stepper struct {
	// prompt returns the text that shows a step asking the user to act outside gofi, such as a
	// code to enter. It is nil for a kind whose sign-in shows none.
	prompt func(prompt signin.Prompt) string
	// several is the failure for a choice of several options, which the terminal does not ask
	// about. It is nil for [signin.ErrNeedsUser].
	several error
	// wait is how long the steps may take when the options name no wait, or 0 for as long as the
	// sign-in takes.
	wait time.Duration
}

// question is how the terminal asks for one secret field of a sign-in.
type question struct {
	// prompt is shown before the answer, with %s for the user where it names one.
	prompt string
	// failure names the failure to read the answer.
	failure string
}

// defaultWait is how long the sign-ins the user approves on the server wait for approval. Those
// are Jellyfin's Quick Connect and Plex.
const defaultWait = 5 * time.Minute

// errNotApproved is returned when the user did not approve a sign-in in time.
var errNotApproved = errors.New("the sign-in was not approved in time, run the command again")

// askSecrets asks on the terminal for each secret field of a sign-in method, in the order the
// method declares them. The kind's questions word them.
//
// Parameters:
//   - ctx: bounds the questions.
//   - method: the sign-in method.
//   - questions: how to ask for each secret field, by field name.
//   - user: the user a password is asked for.
//   - opts: the prompt.
//
// Returns:
//   - map[string]secrets.Secret: the answers, by field name.
//   - error: the prompt's failure, named as the question names it.
func askSecrets(
	ctx context.Context, method *signin.Method, questions map[string]question, user string, opts *options,
) (map[string]secrets.Secret, error) {
	answers := map[string]secrets.Secret{}

	for _, field := range method.Fields {
		if !field.Secret {
			continue
		}

		asked := questions[field.Name]

		prompt := asked.prompt
		if strings.Contains(prompt, "%s") {
			prompt = fmt.Sprintf(prompt, user)
		}

		answer, err := opts.Ask(prompt)(ctx)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", asked.failure, err)
		}

		answers[field.Name] = answer
	}

	return answers, nil
}

// methodOf returns the declaration of a kind's sign-in method.
//
// Parameters:
//   - methods: the kind's methods.
//   - name: the method's name.
//
// Returns:
//   - *signin.Method: the method.
//   - error: [signin.ErrUnknownMethod] for a method the kind does not declare.
func methodOf(methods []signin.Method, name string) (*signin.Method, error) {
	for i := range methods {
		if methods[i].Name == name {
			return &methods[i], nil
		}
	}

	return nil, fmt.Errorf("%w: %q", signin.ErrUnknownMethod, name)
}

// choose takes the only option of a choice, which the terminal does not ask about.
//
// Parameters:
//   - choice: the choice.
//
// Returns:
//   - error: several with the options' names for a choice of several, [signin.ErrNeedsUser]
//     when several is nil, or the pick's failure.
func (s *stepper) choose(choice *signin.Choose) error {
	switch {
	case len(choice.Options) == 1:
		return choice.Pick(0) //nolint:wrapcheck // The sign-in's failure says what failed.
	case s.several != nil:
		return fmt.Errorf("%w: %s", s.several, strings.Join(choice.Options, ", "))
	default:
		return signin.ErrNeedsUser
	}
}

// failure reads a failure of the sign-in: a code that expired ([signin.ErrCodeExpired]) and a
// wait that ran out mean the user did not approve it in time.
//
// Parameters:
//   - ctx: the steps' own context.
//   - waitCtx: the wait's context.
//   - err: the failure.
//
// Returns:
//   - error: the failure of a sign-in not approved in time, or err as it is.
func (s *stepper) failure(ctx, waitCtx context.Context, err error) error {
	if ctx.Err() == nil && waitCtx.Err() != nil || errors.Is(err, signin.ErrCodeExpired) {
		return errNotApproved
	}

	return err
}

// step takes one step of a sign-in. A prompt shows, or reads a pasted address. A choice takes its
// only option.
//
// Parameters:
//   - ctx: bounds a pasted address's wait.
//   - out: where the prompts show.
//   - flow: the sign-in.
//   - step: the step.
//   - opts: the prompt.
//
// Returns:
//   - signin.Result: what the sign-in found, once done.
//   - bool: whether the sign-in is done.
//   - error: as take returns.
func (s *stepper) step(
	ctx context.Context, out io.Writer, flow signin.Flow, step signin.Step, opts *options,
) (signin.Result, bool, error) {
	switch step := step.(type) {
	case signin.Done:
		return step.Result, true, nil
	case signin.Prompt:
		if step.Paste != nil {
			found, err := approvePasted(ctx, out, flow, &step, s.prompt(step), opts)

			return found, true, err
		}

		return signin.Result{}, false, output.Line(out, "%s", s.prompt(step))
	case signin.Choose:
		return signin.Result{}, false, s.choose(&step)
	default:
		return signin.Result{}, false, signin.ErrNeedsUser
	}
}

// take takes a sign-in's steps on the terminal until it is done. Each prompt shows, and the step
// that follows it waits for the user's approval. A choice of one option takes it. A prompt that
// takes a pasted address waits for whichever comes first: the browser at the loopback listener,
// which the user confirms with enter, or an address pasted on the terminal. The steps stop once
// the wait has passed. The sign-in is closed as it ends.
//
// Parameters:
//   - ctx: bounds the steps.
//   - out: where the prompts show.
//   - flow: the sign-in.
//   - opts: the prompt, and the wait that replaces the stepper's.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: the failure of a sign-in not approved in time when the wait ran out or the code
//     expired, the output failure, several for a choice of several options, [signin.ErrNeedsUser]
//     for a step the terminal cannot take, or the sign-in's failure.
func (s *stepper) take(
	ctx context.Context, out io.Writer, flow signin.Flow, opts *options,
) (signin.Result, error) {
	defer func() { _ = flow.Close() }()

	waitCtx, cancel := ctx, context.CancelFunc(func() {})
	if wait := cmp.Or(opts.Wait, s.wait); wait > 0 {
		waitCtx, cancel = context.WithTimeout(ctx, wait)
	}

	defer cancel()

	for {
		step, err := flow.Next(waitCtx)
		if err != nil {
			return signin.Result{}, s.failure(ctx, waitCtx, err)
		}

		found, done, err := s.step(waitCtx, out, flow, step, opts)
		if done || err != nil {
			return found, err
		}
	}
}
