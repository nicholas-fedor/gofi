// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"cmp"
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	jellyfinkind "github.com/nicholas-fedor/gofi/internal/source/kinds/jellyfin"
	subsonickind "github.com/nicholas-fedor/gofi/internal/source/kinds/subsonic"
)

// editSubsonic changes a Subsonic server's address, user or password through
// [accounts.Revise], filling in what the flags leave out from the server as it is.
//
// Parameters:
//   - ctx: bounds the login and the writes.
//   - out: where the plain http warning goes.
//   - sess: the session.
//   - acct: the source.
//   - change: what changes.
//   - opts: the kinds, the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - string: the address and user, or "" when only the name changes.
//   - error: the prompt, login, database or secrets failure.
func editSubsonic(
	ctx context.Context, out io.Writer, sess *session.Session, acct *accounts.Account, change *edit, opts *options,
) (string, error) {
	if change.URL == "" && change.User == "" && !change.Password {
		return "", nil
	}

	in := signin.Inputs{
		Text: map[string]string{
			signin.FieldURL: cmp.Or(change.URL, acct.URL), signin.FieldUser: cmp.Or(change.User, acct.User),
		},
		Secrets: map[string]secrets.Secret{},
	}

	err := warnPlain(out, in.Text[signin.FieldURL])
	if err != nil {
		return "", err
	}

	kind, store, err := kindAndStore(ctx, accounts.KindSubsonic, opts)
	if err != nil {
		return "", err
	}

	if change.Password {
		in.Secrets, err = askPassword(ctx, accounts.KindSubsonic, in.Text[signin.FieldUser], opts)
		if err != nil {
			return "", err
		}
	}

	updated, err := accounts.Revise(ctx, sess.Store, store, kind, acct, subsonickind.MethodPassword, &in, opts.HTTP)
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return serverSummary(&updated), nil
}

// editJellyfin changes a Jellyfin server's address through [accounts.Revise], keeping its token.
// Or it signs in to the server again with a password or Quick Connect, as source add jellyfin
// does. It then stores the new token through [accounts.RecordAgain]. A new sign-in keeps the
// device the server knows gofi by.
//
// Parameters:
//   - ctx: bounds the sign-in and the writes.
//   - out: where the Quick Connect code and the plain http warning go.
//   - sess: the session.
//   - acct: the source.
//   - change: what changes.
//   - opts: the kinds, the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - string: the address and user, or "" when only the name changes.
//   - error: the failure of a sign-in not approved in time, or the prompt, sign-in, database or
//     secrets failure.
func editJellyfin(
	ctx context.Context, out io.Writer, sess *session.Session, acct *accounts.Account, change *edit, opts *options,
) (string, error) {
	if change.URL == "" && !change.Password && !change.QuickConnect {
		return "", nil
	}

	rawURL := cmp.Or(change.URL, acct.URL)

	err := warnPlain(out, rawURL)
	if err != nil {
		return "", err
	}

	kind, store, err := kindAndStore(ctx, accounts.KindJellyfin, opts)
	if err != nil {
		return "", err
	}

	var updated accounts.Account

	if change.Password || change.QuickConnect {
		found, signInErr := signInJellyfinAgain(ctx, out, kind, rawURL, acct, change, opts)
		if signInErr != nil {
			return "", fmt.Errorf("log in: %w", signInErr)
		}

		updated, err = accounts.RecordAgain(ctx, sess.Store, store, acct, &found)
	} else {
		in := signin.Inputs{Text: map[string]string{signin.FieldURL: rawURL}, Secrets: nil}

		updated, err = accounts.Revise(ctx, sess.Store, store, kind, acct, jellyfinkind.MethodPassword, &in, opts.HTTP)
	}

	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return serverSummary(&updated), nil
}

// signInJellyfinAgain signs in to a Jellyfin server again, as source add jellyfin does. It signs
// in with the password it asks for, or through Quick Connect. Quick Connect shows the code and
// waits for its approval.
//
// Parameters:
//   - ctx: bounds the sign-in.
//   - out: where the code is shown.
//   - kind: the Jellyfin kind.
//   - rawURL: the server address.
//   - acct: the server signed in to again.
//   - change: the user, and whether Quick Connect signs in.
//   - opts: the prompt and the HTTP client.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: the failure of a sign-in not approved in time, the prompt failure, or the sign-in
//     failure.
func signInJellyfinAgain(
	ctx context.Context, out io.Writer, kind accounts.Kind, rawURL string, acct *accounts.Account, change *edit,
	opts *options,
) (signin.Result, error) {
	in := signin.Inputs{Text: map[string]string{signin.FieldURL: rawURL}, Secrets: map[string]secrets.Secret{}}
	method := jellyfinkind.MethodQuickConnect

	if !change.QuickConnect {
		user := cmp.Or(change.User, acct.User)

		password, err := askPassword(ctx, accounts.KindJellyfin, user, opts)
		if err != nil {
			return signin.Result{}, err
		}

		method, in.Text[signin.FieldUser], in.Secrets = jellyfinkind.MethodPassword, user, password
	}

	flow, err := kind.Begin(ctx, method, &in, acct, nil, opts.HTTP)
	if err != nil {
		return signin.Result{}, err //nolint:wrapcheck // The caller names the source.
	}

	steps := additionOf(accounts.KindJellyfin).steps

	return steps.take(ctx, out, flow, opts)
}

// kindAndStore returns the kind a server's edit signs in with and the open secrets store, which
// keeps the server's credentials.
//
// Parameters:
//   - ctx: bounds opening the store.
//   - name: the kind, such as [accounts.KindSubsonic].
//   - opts: the kinds and the secrets store.
//
// Returns:
//   - accounts.Kind: the kind.
//   - secrets.Store: the store.
//   - error: the kind's or the store's failure.
//
//nolint:ireturn // The kind is behind the contract, and the store is the backend the user chose.
func kindAndStore(ctx context.Context, name string, opts *options) (accounts.Kind, secrets.Store, error) {
	kind, err := opts.Connector.Kind(name)
	if err != nil {
		return nil, nil, err //nolint:wrapcheck // The caller names the source.
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return nil, nil, err
	}

	return kind, store, nil
}

// askPassword asks for a server's password on the terminal, as source add asks for it.
//
// Parameters:
//   - ctx: bounds the question.
//   - kind: the server's kind, whose addition words the question.
//   - user: the user the password is for.
//   - opts: the prompt.
//
// Returns:
//   - map[string]secrets.Secret: the password, under [signin.FieldPassword].
//   - error: the prompt's failure.
func askPassword(ctx context.Context, kind, user string, opts *options) (map[string]secrets.Secret, error) {
	password := signin.Method{Name: "", Label: "", Fields: []signin.Field{
		{Name: signin.FieldPassword, Label: "Password", Secret: true, Optional: false},
	}}

	return askSecrets(ctx, &password, additionOf(kind).questions, user, opts)
}

// serverSummary describes a server as source edit reports it.
//
// Parameters:
//   - acct: the server's account.
//
// Returns:
//   - string: such as nick at https://music.example, or the address alone with no user.
func serverSummary(acct *accounts.Account) string {
	if acct.User == "" {
		return acct.URL
	}

	return acct.User + " at " + acct.URL
}
