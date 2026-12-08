// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"io"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/cli/cmd/source/steps"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// signInAgain signs the source in again with method, as source add signs in, and gives it its new
// name. It opens the secrets store first. It uses the credentials the source keeps for the method,
// or ones asked for on the terminal when the source keeps none or the store does not hold them.
// Then it shows the sign-in's steps.
//
// Parameters:
//   - ctx: bounds the sign-in and the writes.
//   - out: where the steps show.
//   - accts: the accounts manager.
//   - acct: the source.
//   - name: the source's new name, or its own.
//   - method: the sign-in method.
//   - in: what the edit gives beside the credentials.
//   - opts: asks for the credentials and takes the steps.
//
// Returns:
//   - error: the store's or the prompt's failure, or the sign-in's failure as the kind's addition
//     words it.
func signInAgain(
	ctx context.Context, out io.Writer, accts *manager.Manager, acct *accounts.Account, name, method string,
	in *signin.Inputs, opts *options,
) error {
	_, err := accts.OpenSecrets(ctx)
	if err != nil {
		return err
	}

	add := additionOf(acct.Kind)

	flow, err := beginAgain(ctx, accts, acct, add, method, in, opts)
	if err != nil {
		return err
	}

	flow, err = add.steps.Take(ctx, out, flow, opts.stepOptions())
	if err != nil {
		return signInFailed(add, acct.Name, method, err)
	}

	_, err = accts.EditSignIn(ctx, acct.Key(), name, flow)

	return err
}

// beginAgain starts signing the source in again with method. It starts with the credentials the
// source keeps when it keeps every secret the method takes. When it keeps none, or the store does
// not hold them, it asks for them on the terminal, as source add asks for them.
//
// Parameters:
//   - ctx: bounds the start and the questions.
//   - accts: the accounts manager.
//   - acct: the source.
//   - add: the kind's addition, whose questions word the credentials.
//   - method: the sign-in method.
//   - in: what the edit gives beside the credentials.
//   - opts: asks for the credentials.
//
// Returns:
//   - signin.Flow: the sign-in, past its first step.
//   - error: the declaration's or the prompt's failure, or the start's failure as the kind's
//     addition words it.
//
//nolint:ireturn // The manager hands out the flow of a sign-in.
func beginAgain(
	ctx context.Context, accts *manager.Manager, acct *accounts.Account, add *addition, method string,
	in *signin.Inputs, opts *options,
) (signin.Flow, error) {
	decl, err := accts.Declaration(acct.Kind)
	if err != nil {
		return nil, err
	}

	declared, err := signin.MethodNamed(decl.Methods, method)
	if err != nil {
		return nil, err //nolint:wrapcheck // signin names the method it does not know.
	}

	if keepsSecrets(acct, declared) {
		flow, startErr := accts.BeginAgain(ctx, acct.Key(), method, in)

		switch {
		case startErr == nil:
			return flow, nil
		case !errors.Is(startErr, secrets.ErrNotFound):
			return nil, againFailed(add, startErr)
		default:
		}
	}

	given, err := steps.AskSecrets(ctx, declared, add.questions, "", opts.stepOptions())
	if err != nil {
		return nil, err //nolint:wrapcheck // The question names what it asked.
	}

	asked := signin.Inputs{Text: in.Text, Secrets: given, SignInAgain: in.SignInAgain}

	flow, err := accts.BeginAgain(ctx, acct.Key(), method, &asked)
	if err != nil {
		return nil, againFailed(add, err)
	}

	return flow, nil
}

// keepsSecrets reports whether a source keeps every secret a sign-in method takes, such as the
// client of the app it signed in with.
//
// Parameters:
//   - acct: the source.
//   - method: the sign-in method.
//
// Returns:
//   - bool: whether the source's credential fields include each of the method's secret fields.
func keepsSecrets(acct *accounts.Account, method *signin.Method) bool {
	for _, field := range method.Fields {
		if field.Secret && !slices.Contains(acct.Fields, field.Name) {
			return false
		}
	}

	return true
}

// askPassword asks for a server's password on the terminal, as source add asks for it, once the
// secrets store is open.
//
// Parameters:
//   - ctx: bounds the store and the question.
//   - accts: opens the secrets store.
//   - kind: the server's kind, whose addition words the question.
//   - user: the user the password is for.
//   - opts: the prompt.
//
// Returns:
//   - map[string]secrets.Secret: the password, under [signin.FieldPassword].
//   - error: the store's or the prompt's failure.
func askPassword(
	ctx context.Context, accts *manager.Manager, kind, user string, opts *options,
) (map[string]secrets.Secret, error) {
	_, err := accts.OpenSecrets(ctx)
	if err != nil {
		return nil, err
	}

	password := signin.Method{Name: "", Label: "", Page: "", Redirect: "", Fields: []signin.Field{{
		Name: signin.FieldPassword, Label: "Password", Secret: true, Optional: false, EditRequired: false, Kept: false,
	}}}

	//nolint:wrapcheck // The question names what it asked.
	return steps.AskSecrets(ctx, &password, additionOf(kind).questions, user, opts.stepOptions())
}
