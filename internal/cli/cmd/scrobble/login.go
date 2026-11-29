// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

var (
	// errUnexpectedStep is returned for a sign-in step the terminal cannot take, such as a choice.
	errUnexpectedStep = errors.New("the sign-in asks for a step the terminal cannot take")
	// errNoAnswer is returned when a credential the user gave is empty.
	errNoAnswer = errors.New("nothing was entered")
)

// login links a service, as gofi scrobble <service> login does. It opens the secrets store first,
// then asks for each field of the service's usual sign-in method. It prints the page a sign-in
// shows, such as Last.fm's, and waits until the user allows gofi there. Once the service takes the
// sign-in, it stores the credentials and records the link.
//
// Parameters:
//   - ctx: bounds the prompts, the calls and the writes.
//   - out: where the page and the result go.
//   - sess: the session with the database.
//   - service: the service.
//   - opts: the secrets store, the prompts and the network.
//
// Returns:
//   - error: the secrets store's failure, a missing answer, the sign-in's failure, or the
//     secrets or database failure.
func login(ctx context.Context, out io.Writer, sess *session.Session, service scrobble.Service, opts *options) error {
	store, err := opts.secrets(ctx)
	if err != nil {
		return err
	}

	method := service.Methods()[0]

	in, err := askFields(ctx, service, &method, opts.ask)
	if err != nil {
		return err
	}

	flow, err := service.Begin(ctx, method.Name, in, opts.http)
	if err != nil {
		return err //nolint:wrapcheck // The service names its failure.
	}

	defer func() { _ = flow.Close() }()

	for {
		step, nextErr := flow.Next(ctx)
		if nextErr != nil {
			return nextErr //nolint:wrapcheck // The service names its failure.
		}

		switch step := step.(type) {
		case signin.Prompt:
			err = output.Line(out, "Open this page and allow gofi to scrobble:\n  %s\n", step.URL)
		case signin.Done:
			return linked(ctx, out, sess, store, service, &step.Result)
		default:
			err = fmt.Errorf("%w: %T", errUnexpectedStep, step)
		}

		if err != nil {
			return err
		}
	}
}

// askFields asks for each field of a sign-in method without echo, each question led by the
// service, such as ListenBrainz user token.
//
// Parameters:
//   - ctx: bounds the prompts.
//   - service: the service, whose label leads each question.
//   - method: the method.
//   - ask: asks the questions.
//
// Returns:
//   - *signin.Inputs: the answers, by field name.
//   - error: a missing answer, or the terminal's failure.
func askFields(
	ctx context.Context, service scrobble.Service, method *signin.Method, ask secrets.Asker,
) (*signin.Inputs, error) {
	in := &signin.Inputs{Text: map[string]string{}, Secrets: map[string]secrets.Secret{}, SignInAgain: false}

	for _, field := range method.Fields {
		answer, err := askCredential(ctx, ask, service.Label()+" "+field.Label+": ")
		if err != nil {
			return nil, err
		}

		if field.Secret {
			in.Secrets[field.Name] = answer
		} else {
			in.Text[field.Name] = answer.Reveal()
		}
	}

	return in, nil
}

// linked stores a sign-in the service took and says which account it linked.
//
// Parameters:
//   - ctx: bounds the writes.
//   - out: where the result goes.
//   - sess: the session with the database.
//   - store: the secrets store.
//   - service: the service.
//   - result: the sign-in's result.
//
// Returns:
//   - error: the secrets, database or write failure.
func linked(
	ctx context.Context, out io.Writer, sess *session.Session, store secrets.Store, service scrobble.Service,
	result *signin.Result,
) error {
	err := scrobble.Link(ctx, sess.Store, store, service, result)
	if err != nil {
		return err //nolint:wrapcheck // scrobble errors already say what failed.
	}

	return output.Line(out, "Linked %s as %s.\n", service.Label(), result.User)
}

// askCredential asks for one credential and refuses an empty answer.
//
// Parameters:
//   - ctx: bounds the question.
//   - asker: asks it.
//   - label: the question.
//
// Returns:
//   - secrets.Secret: the answer.
//   - error: a refusal of an empty answer, or the prompt failure.
func askCredential(ctx context.Context, asker secrets.Asker, label string) (secrets.Secret, error) {
	answer, err := asker(label)(ctx)
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("ask %s%w", label, err)
	}

	if answer.Empty() {
		return secrets.Secret{}, fmt.Errorf("%s%w", label, errNoAnswer)
	}

	return answer, nil
}
