// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Inputs are what the user gave for one sign-in method, by field name.
type Inputs struct {
	// Text holds the fields shown as typed, such as the server's address.
	Text map[string]string
	// Secrets holds the fields kept from view, such as a password. They are stored in the secrets
	// store alone and are kept out of every log and error.
	Secrets map[string]secrets.Secret
	// SignInAgain reports whether the user asks an edit to sign in again, such as with --sign-in
	// or --quick-connect, rather than keep the sign-in the source has.
	SignInAgain bool
}

// Flow is one sign-in under way. The caller takes its steps with Next until [Done]. It closes the
// flow once it is done with it, whether the flow finished or not.
type Flow interface {
	// Next takes the flow's next step. It may wait on the service, such as a login request.
	Next(ctx context.Context) (Step, error)
	// Close ends the flow and drops what it holds, such as a code the service gave.
	Close() error
}

// Step is one step of a [Flow], such as [Done].
type Step interface {
	// step marks the step types.
	step()
}

// Prompt is a step in which the user does something outside gofi, such as entering a code in
// the service. The flow's next step waits until the user did it.
type Prompt struct {
	// Listening is why gofi cannot listen for the browser coming back to Redirect, or nil. Without
	// a listener the sign-in is left to a pasted address.
	Listening error
	// Paste takes the address the browser ended on, as the user pastes it. It approves the sign-in
	// with that address while the flow's next step waits. It is nil for a sign-in that takes no
	// pasted address.
	Paste func(ctx context.Context, address string) error
	// Code is what the user enters, such as 482193, or "".
	Code string
	// URL is the page the user approves the sign-in on, or "" when the service names none.
	URL string
	// Redirect is the address the service sends the browser back to, or "". The user registers it
	// with their app.
	Redirect string
	// Expires is how long the code is valid, or 0 when the service did not say.
	Expires time.Duration
}

// Choose is a step in which the user chooses one of its options, such as one of the account's
// servers. The caller records the choice with Pick, and the flow's next step goes on with it.
type Choose struct {
	// Several is the refusal a frontend that does not ask returns for a choice of several
	// options, with their names, such as the account's several servers. It matches
	// [ErrSeveralChoices], or is nil for a choice only a frontend that asks can take.
	Several error
	// Pick records the choice, by its index in Options.
	Pick func(index int) error
	// Options names what the user chooses from, in order.
	Options []string
}

// Done is the last step of a flow, with its result.
type Done struct {
	// Result is what the sign-in found.
	Result Result
}

// Result is what a sign-in found: the account to store with its credentials, and what to show
// of it. The credentials are the ones the service hands out for later calls, such as a salted
// token. They are never a password the user typed.
type Result struct {
	// Secrets are the credentials to keep in the secrets store, by field name.
	Secrets map[string]secrets.Secret
	// Extra are the account's details that are no credentials, by name. A user ID is one.
	Extra map[string]string
	// Name is a name for the account the user did not name, such as the server's software.
	Name string
	// URL is the address the account reaches its service at.
	URL string
	// User is the account's user on the service, or "".
	User string
	// Software is the software the service runs, such as "navidrome", or "".
	Software string
	// Summary says what signed in for the user, such as Navidrome 0.58.
	Summary string
	// Albums is how many albums the source holds, or [UnknownCount] when it does not say.
	Albums int
}

// once is a flow of one step, which signs in when it is taken.
type once struct {
	// signIn signs in.
	signIn func(ctx context.Context) (Result, error)
	// taken reports whether the step was taken.
	taken bool
}

// UnknownCount is a count a service does not give.
const UnknownCount = -1

// defaultWait is how long a sign-in waits for the user's approval when its service gives no
// expiry, as Jellyfin's Quick Connect does not.
const defaultWait = 5 * time.Minute

// The names of the fields most sign-in methods take.
const (
	// FieldURL is the address of the service, as typed.
	FieldURL = "url"
	// FieldUser is the user on the service, as typed.
	FieldUser = "user"
	// FieldPassword is the user's password, a secret.
	FieldPassword = "password"
)

var (
	// ErrFlowDone is returned by Next once a flow has handed out its last step.
	ErrFlowDone = errors.New("the sign-in is done")
	// ErrNeedsUser is returned by [Finish] for a flow that waits on the user, such as one that
	// shows a code to enter on another device.
	ErrNeedsUser = errors.New("the sign-in needs the user")
	// ErrNoChoice is returned by a [Choose] step's Pick for an index outside its options.
	ErrNoChoice = errors.New("no such choice")
	// ErrUnknownMethod is returned for a sign-in method a kind does not offer.
	ErrUnknownMethod = errors.New("unknown sign-in method")
)

// The step types.
var (
	_ Step = Prompt{Listening: nil, Paste: nil, Code: "", URL: "", Redirect: "", Expires: 0}
	_ Step = Choose{Several: nil, Pick: nil, Options: nil}
	_ Step = Done{Result: Result{}}
)

// The flow of one step.
var _ Flow = (*once)(nil)

// Once returns a flow of one step for a service that signs in with one request, such as a login
// with a password. The flow's only step is [Done] with what signIn found.
//
// Parameters:
//   - signIn: signs in, when the step is taken.
//
// Returns:
//   - Flow: the flow.
//
//nolint:ireturn,iface // A kind's Begin hands out the Flow contract, not the one-step type behind it.
func Once(signIn func(ctx context.Context) (Result, error)) Flow {
	return &once{signIn: signIn, taken: false}
}

// Finish takes the last step of a flow that needs nothing more from the user, and closes it.
// That is the only step of a flow that needs nothing from the user. Or it is the step that
// follows the [Prompt] the user was shown, which waits until the user did what it asked.
//
// Parameters:
//   - ctx: bounds the steps.
//   - flow: the flow.
//
// Returns:
//   - Result: what the sign-in found.
//   - error: a step's failure, or [ErrNeedsUser] for a step the user must take part in.
func Finish(ctx context.Context, flow Flow) (Result, error) {
	defer func() { _ = flow.Close() }()

	step, err := flow.Next(ctx)
	if err != nil {
		return Result{}, err //nolint:wrapcheck // The flow's failure says what failed.
	}

	done, ok := step.(Done)
	if !ok {
		return Result{}, ErrNeedsUser
	}

	return done.Result, nil
}

// ApprovalWait returns how long a sign-in waits for the user to do what its prompt asks. That is
// as long as the service says the prompt's code is valid, or five minutes when the service gives
// no expiry.
//
// Parameters:
//   - prompt: the prompt the user was shown.
//
// Returns:
//   - [time.Duration]: the wait.
func ApprovalWait(prompt *Prompt) time.Duration {
	if prompt.Expires > 0 {
		return prompt.Expires
	}

	return defaultWait
}

// Expired reads the failure of a wait for approval whose time ran out as the expired code it is.
//
// Parameters:
//   - ctx: the wait's context, bounded by [ApprovalWait].
//   - err: the wait's failure, or nil.
//
// Returns:
//   - error: err, matching [ErrCodeExpired] when the wait ran out, or nil.
func Expired(ctx context.Context, err error) error {
	if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%w: %w", ErrCodeExpired, err)
	}

	return err
}

// HasSecret reports whether the user gave a secret, such as a password.
//
// Returns:
//   - bool: whether a secret field has a value.
func (in *Inputs) HasSecret() bool {
	for _, secret := range in.Secrets {
		if !secret.Empty() {
			return true
		}
	}

	return false
}

// step marks Prompt as a step.
func (Prompt) step() {}

// step marks Choose as a step.
func (Choose) step() {}

// step marks Done as a step.
func (Done) step() {}

// Close does nothing, since the flow holds nothing.
//
// Returns:
//   - error: nil.
func (*once) Close() error {
	return nil
}

// Next signs in, once.
//
// Parameters:
//   - ctx: bounds the sign-in.
//
// Returns:
//   - Step: [Done] with what the sign-in found.
//   - error: the sign-in's failure, or [ErrFlowDone] once the step was taken.
//
//nolint:ireturn // A flow hands out the steps of every type.
func (o *once) Next(ctx context.Context) (Step, error) {
	if o.taken {
		return nil, ErrFlowDone
	}

	o.taken = true

	result, err := o.signIn(ctx)
	if err != nil {
		return nil, err
	}

	return Done{Result: result}, nil
}
