// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package steps

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// Options is what the steps reach the terminal and the clock through.
type Options struct {
	// Ask asks for secrets and for a pasted address.
	Ask secrets.Asker
	// Wait is how long a sign-in may take from its start, in place of the waits its prompts
	// allow, or 0 for the waits [signin.ApprovalWait] gives.
	Wait time.Duration
}

// Stepper is how the terminal takes the steps of one kind's sign-in.
type Stepper struct {
	// Prompt returns the text that shows a step asking the user to act outside gofi, such as a
	// code to enter. It is nil for a kind whose sign-in shows none.
	Prompt func(prompt signin.Prompt) string
	// Several is the failure for a choice of several options, which the terminal does not ask
	// about. It is nil for [signin.ErrNeedsUser].
	Several error
}

// Question is how the terminal asks for one secret field of a sign-in.
type Question struct {
	// Prompt is shown before the answer, with %s for the user where it names one.
	Prompt string
	// Failure names the failure to read the answer.
	Failure string
}

// ErrNotApproved is returned when the user did not approve a sign-in in time.
var ErrNotApproved = errors.New("the sign-in was not approved in time, run the command again")

// AskSecrets asks on the terminal for each secret field of a sign-in method, in the order the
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
func AskSecrets(
	ctx context.Context, method *signin.Method, questions map[string]Question, user string, opts *Options,
) (map[string]secrets.Secret, error) {
	answers := map[string]secrets.Secret{}

	for _, field := range method.Fields {
		if !field.Secret {
			continue
		}

		asked := questions[field.Name]

		prompt := asked.Prompt
		if strings.Contains(prompt, "%s") {
			prompt = fmt.Sprintf(prompt, user)
		}

		answer, err := opts.Ask(prompt)(ctx)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", asked.Failure, err)
		}

		answers[field.Name] = answer
	}

	return answers, nil
}

// Take takes a sign-in's steps on the terminal until it is done, and hands back a flow whose only
// step is the result, for the accounts manager to store. Each prompt shows, and the step that
// follows it waits for the user's approval, as long as the prompt's code stays valid or five
// minutes when the service names no expiry. A choice of one option takes it. A prompt that takes
// a pasted address waits for whichever comes first: the browser at the loopback listener, which
// the user confirms with enter, or an address pasted on the terminal. The sign-in is closed as its
// steps end.
//
// Parameters:
//   - ctx: bounds the steps.
//   - out: where the prompts show.
//   - flow: the sign-in.
//   - opts: the prompt, and the wait that replaces the prompts' own.
//
// Returns:
//   - signin.Flow: a flow whose only step is what the sign-in found.
//   - error: [ErrNotApproved] when the wait ran out or the code expired, the output failure,
//     Several for a choice of several options, [signin.ErrNeedsUser] for a step the terminal
//     cannot take, or the sign-in's failure.
//
//nolint:ireturn // The accounts manager takes the result as a flow, as every sign-in hands it out.
func (s *Stepper) Take(ctx context.Context, out io.Writer, flow signin.Flow, opts *Options) (signin.Flow, error) {
	found, err := s.takeSteps(ctx, out, flow, opts)
	if err != nil {
		return nil, err
	}

	return signin.Once(func(context.Context) (signin.Result, error) { return found, nil }), nil
}

// choose takes the only option of a choice, which the terminal does not ask about.
//
// Parameters:
//   - choice: the choice.
//
// Returns:
//   - error: Several with the options' names for a choice of several, [signin.ErrNeedsUser]
//     when Several is nil, or the pick's failure.
func (s *Stepper) choose(choice *signin.Choose) error {
	switch {
	case len(choice.Options) == 1:
		return choice.Pick(0) //nolint:wrapcheck // The sign-in's failure says what failed.
	case s.Several != nil:
		return fmt.Errorf("%w: %s", s.Several, strings.Join(choice.Options, ", "))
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
//   - error: [ErrNotApproved], or err as it is.
func (*Stepper) failure(ctx, waitCtx context.Context, err error) error {
	if ctx.Err() == nil && waitCtx.Err() != nil || errors.Is(err, signin.ErrCodeExpired) {
		return ErrNotApproved
	}

	return err
}

// next takes the sign-in's next step before deadline, and sets deadline to the wait a prompt
// allows when the options name no wait of their own.
//
// Parameters:
//   - ctx: bounds the steps.
//   - out: where the prompts show.
//   - flow: the sign-in.
//   - opts: the prompt, and the wait that replaces the prompts' own.
//   - deadline: when the wait runs out, or the zero time for no bound.
//
// Returns:
//   - signin.Result: what the sign-in found, once done.
//   - bool: whether the sign-in is done.
//   - error: as [Stepper.Take] returns.
func (s *Stepper) next(
	ctx context.Context, out io.Writer, flow signin.Flow, opts *Options, deadline *time.Time,
) (signin.Result, bool, error) {
	waitCtx, cancel := until(ctx, *deadline)
	defer cancel()

	step, err := flow.Next(waitCtx)
	if err != nil {
		return signin.Result{}, false, s.failure(ctx, waitCtx, err)
	}

	if prompt, ok := step.(signin.Prompt); ok && opts.Wait <= 0 {
		*deadline = time.Now().Add(signin.ApprovalWait(&prompt))
	}

	stepCtx, stop := until(ctx, *deadline)
	defer stop()

	return s.step(stepCtx, out, flow, step, opts)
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
//   - error: as [Stepper.Take] returns.
func (s *Stepper) step(
	ctx context.Context, out io.Writer, flow signin.Flow, step signin.Step, opts *Options,
) (signin.Result, bool, error) {
	switch step := step.(type) {
	case signin.Done:
		return step.Result, true, nil
	case signin.Prompt:
		if step.Paste != nil {
			found, err := approvePasted(ctx, out, flow, &step, s.Prompt(step), opts)

			return found, true, err
		}

		return signin.Result{}, false, output.Line(out, "%s", s.Prompt(step))
	case signin.Choose:
		return signin.Result{}, false, s.choose(&step)
	default:
		return signin.Result{}, false, signin.ErrNeedsUser
	}
}

// takeSteps takes a sign-in's steps as [Stepper.Take] describes, and closes the sign-in. The
// options' wait bounds every step from the start. Without one, the wait a prompt allows bounds
// the steps that follow it.
//
// Parameters:
//   - ctx: bounds the steps.
//   - out: where the prompts show.
//   - flow: the sign-in.
//   - opts: the prompt, and the wait that replaces the prompts' own.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: as [Stepper.Take] returns.
func (s *Stepper) takeSteps(
	ctx context.Context, out io.Writer, flow signin.Flow, opts *Options,
) (signin.Result, error) {
	defer func() { _ = flow.Close() }()

	var deadline time.Time

	if opts.Wait > 0 {
		deadline = time.Now().Add(opts.Wait)
	}

	for {
		found, done, err := s.next(ctx, out, flow, opts, &deadline)
		if done || err != nil {
			return found, err
		}
	}
}

// until returns a context of ctx that ends at deadline.
//
// Parameters:
//   - ctx: the parent.
//   - deadline: when the context ends, or the zero time for when ctx does.
//
// Returns:
//   - [context.Context]: the context.
//   - [context.CancelFunc]: releases it.
func until(ctx context.Context, deadline time.Time) (context.Context, context.CancelFunc) {
	if deadline.IsZero() {
		return context.WithCancel(ctx)
	}

	return context.WithDeadline(ctx, deadline)
}
