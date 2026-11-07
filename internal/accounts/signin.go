// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Kind signs in to the sources of one kind, such as Subsonic servers. It also declares the kind to
// the frontends and plans the kind's edits, so no frontend repeats a kind's rules.
//
//nolint:interfacebloat // One kind's whole contract with the manager and the frontends, met by each driver.
type Kind interface {
	// Begin starts signing in with one of the kind's methods and what the user gave for it. It
	// signs in to a new source when existing is nil. Otherwise it signs in to the existing source
	// again, whose credentials creds holds.
	Begin(
		ctx context.Context, method string, in *signin.Inputs, existing *Account, creds secrets.Store,
		client *http.Client,
	) (signin.Flow, error)
	// Connect builds the source of an account and the player that plays it from its stored
	// credentials, without contacting the service. The secrets store keeps the tokens a service
	// renews. A source that cannot be built comes back with its Err set, listings that fail with
	// it, and the zero Player.
	Connect(ctx context.Context, acct *Account, creds secrets.Store, client *http.Client) source.Connection
	// Keeps reports whether a sign-in with method keeps credentials in the secrets store.
	Keeps(method string) bool
	// Methods returns the kind's sign-in methods, each with the fields Begin reads for it, in the
	// order a form offers them.
	Methods() []signin.Method
	// Revise returns the account as an edit that gives no new credential leaves it, such as at a
	// new address. It checks what the edit gives but contacts nothing.
	Revise(acct *Account, in *signin.Inputs) (Account, error)
	// Check signs in with an account's stored credentials, at its address and as its user. The
	// secrets store keeps the tokens a service renews on the way.
	Check(
		ctx context.Context, acct *Account, stored map[string]secrets.Secret, creds secrets.Store,
		client *http.Client,
	) (signin.Result, error)
	// Declaration tells the frontends of the kind: its names, its sign-in methods and the rules
	// its add and edit follow.
	Declaration() Declaration
	// Ready refuses to add a source of the kind that could not play, such as a YouTube source on a
	// computer without yt-dlp. A kind that needs nothing of the computer is always ready.
	Ready(ctx context.Context) error
	// MethodOf returns the sign-in method an account signs in with, as its stored credential fields
	// tell, or "" for a kind whose edit does not tell its methods apart.
	MethodOf(acct *Account) string
	// Summary describes how a source signs in, as the frontends report it after an edit, such as
	// nick at https://music.example.
	Summary(acct *Account) (string, error)
	// CheckEdit refuses what an edit gives that the kind cannot take, before anything is asked,
	// such as a new user without a new sign-in for a server whose credentials belong to its user.
	CheckEdit(acct *Account, in *signin.Inputs) error
	// PlanEdit plans an edit of a source: the sign-in it takes again, the method it revises the
	// source with, and the credentials it forgets. kept reports whether the edit keeps the
	// sign-in the source has, rather than asking to sign in again.
	PlanEdit(acct *Account, in *signin.Inputs, kept bool) (EditPlan, error)
}

// Record stores the account a sign-in found under name, with its credentials in the secrets
// store, as [Add] does.
//
// Parameters:
//   - ctx: bounds the calls.
//   - db: the store.
//   - creds: the secrets store.
//   - kind: the account's kind, such as [KindSubsonic].
//   - name: the account's name.
//   - found: what the sign-in found.
//
// Returns:
//   - Account: the account as stored.
//   - error: the failure of [Add].
func Record(
	ctx context.Context, db *store.Store, creds secrets.Store, kind, name string, found *signin.Result,
) (Account, error) {
	acct := Account{
		Added: time.Time{}, Kind: kind, Name: name, URL: found.URL, User: found.User, Server: found.Software,
		Extra: found.Extra, Fields: nil, ID: 0, InSearch: true,
	}

	return Add(ctx, db, creds, &acct, found.Secrets)
}

// RecordAgain stores what a sign-in to an account again found, as [Relink] does. That is the
// account's credentials, address, user and details. The account keeps its ID and name.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the store.
//   - creds: the secrets store.
//   - acct: the account.
//   - found: what the sign-in found.
//
// Returns:
//   - Account: the account as stored.
//   - error: the failure of [Relink].
func RecordAgain(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *Account, found *signin.Result,
) (Account, error) {
	again := *acct

	again.URL, again.User, again.Extra = found.URL, found.User, found.Extra

	return Relink(ctx, db, creds, &again, found.Secrets)
}

// Begin starts signing in to a new source of kind with method. For a method that keeps
// credentials, it first opens the secrets store, so the user approves nothing that cannot be
// kept. The caller shows the user each [signin.Prompt] the flow hands out. Then it hands the flow
// to [Manager.Add] or closes it.
//
// Parameters:
//   - ctx: bounds the calls.
//   - kind: the source's kind, such as [KindSubsonic].
//   - method: the sign-in method, one the kind offers.
//   - in: what the user gave.
//
// Returns:
//   - signin.Flow: the sign-in.
//   - error: the secrets store failure, [ErrUnknownKind], or the kind's failure, such as
//     [signin.ErrUnknownMethod].
//
//nolint:ireturn // The kind hands out the flow of its sign-in.
func (m *Manager) Begin(ctx context.Context, kind, method string, in *signin.Inputs) (signin.Flow, error) {
	signer, err := m.kind(kind)
	if err != nil {
		return nil, err
	}

	if signer.Keeps(method) {
		_, err = m.OpenSecrets(ctx)
		if err != nil {
			return nil, err
		}
	}

	flow, err := signer.Begin(ctx, method, in, nil, nil, m.http)
	if err != nil {
		return nil, err //nolint:wrapcheck // The kind's failure says what failed.
	}

	return flow, nil
}

// BeginAgain starts signing in to the source with key again, as [Manager.Begin] does, and also
// opens the secrets store for a source that keeps credentials. The kind starts from the source's
// account and its stored credentials, such as the device its tokens are tied to. The caller hands
// the flow to [Manager.SignInAgain] or [Manager.EditSignIn], or closes it.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the source's key.
//   - method: the sign-in method, one the source's kind offers.
//   - in: what the user gave.
//
// Returns:
//   - signin.Flow: the sign-in.
//   - error: the secrets store failure, [ErrNoAccount], [ErrUnknownKind], or the kind's failure.
//
//nolint:ireturn // The kind hands out the flow of its sign-in.
func (m *Manager) BeginAgain(ctx context.Context, key, method string, in *signin.Inputs) (signin.Flow, error) {
	acct, err := m.ByKey(ctx, key)
	if err != nil {
		return nil, err
	}

	signer, err := m.kind(acct.Kind)
	if err != nil {
		return nil, err
	}

	var creds secrets.Store

	if signer.Keeps(method) || len(acct.Fields) > 0 {
		creds, err = m.OpenSecrets(ctx)
		if err != nil {
			return nil, err
		}
	}

	flow, err := signer.Begin(ctx, method, in, &acct, creds, m.http)
	if err != nil {
		return nil, err //nolint:wrapcheck // The kind's failure says what failed.
	}

	return flow, nil
}

// Test signs in to a source of kind as adding it would, and stores nothing. The method asks
// nothing of the user beyond what in gives, such as a password.
//
// Parameters:
//   - ctx: bounds the sign-in.
//   - kind: the source's kind, such as [KindSubsonic].
//   - method: the sign-in method, one the kind offers.
//   - in: what the user gave.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: [ErrUnknownKind], [signin.ErrNeedsUser], or the sign-in's failure.
func (m *Manager) Test(ctx context.Context, kind, method string, in *signin.Inputs) (signin.Result, error) {
	signer, err := m.kind(kind)
	if err != nil {
		return signin.Result{}, err
	}

	return signIn(ctx, signer, method, in, nil, nil, m.http)
}

// Add takes the last step of a sign-in [Manager.Begin] started. It stores the source under a
// name no source has, built from the name the sign-in found. Then it builds the source's server
// and registers its player, as startup does. A cancel stops the step, such as a wait for the
// user's approval, but not the add that follows it. The secrets store opens only for a sign-in
// that found credentials.
//
// Parameters:
//   - ctx: bounds the step.
//   - kind: the source's kind, the one the sign-in began with.
//   - flow: the sign-in, whose prompts the user was shown. Add closes it.
//
// Returns:
//   - source.Connection: the source's connection, whose Err says why its server could not be built
//     when that failed after the add.
//   - signin.Result: what the sign-in found.
//   - error: the secrets store failure, the sign-in's failure, or the database or secrets
//     failure. Nothing is stored then.
func (m *Manager) Add(ctx context.Context, kind string, flow signin.Flow) (source.Connection, signin.Result, error) {
	found, ctx, cancel, err := approved(ctx, flow)
	if err != nil {
		return source.Connection{}, signin.Result{}, err
	}

	defer cancel()

	var creds secrets.Store

	if len(found.Secrets) > 0 {
		creds, err = m.OpenSecrets(ctx)
		if err != nil {
			return source.Connection{}, signin.Result{}, err
		}
	}

	name, err := m.FreeName(ctx, found.Name)
	if err != nil {
		return source.Connection{}, signin.Result{}, err
	}

	added, err := Record(ctx, m.db, creds, kind, name, &found)
	if err != nil {
		return source.Connection{}, signin.Result{}, err
	}

	return m.Enlist(ctx, creds, &added), found, nil
}

// SignInAgain takes the last step of a sign-in [Manager.BeginAgain] started for the source with
// key. It stores the new credentials and address for the source through [RecordAgain], which
// keeps its ID and name. Then it builds the source's server again. A cancel stops the step but
// not the store that follows it.
//
// Parameters:
//   - ctx: bounds the step.
//   - key: the source's key.
//   - flow: the sign-in, whose prompts the user was shown. SignInAgain closes it.
//
// Returns:
//   - source.Connection: the source's new connection.
//   - error: the sign-in's failure, the secrets store failure, [ErrNoAccount], or the database
//     or secrets failure.
func (m *Manager) SignInAgain(ctx context.Context, key string, flow signin.Flow) (source.Connection, error) {
	found, ctx, cancel, err := approved(ctx, flow)
	if err != nil {
		return source.Connection{}, err
	}

	defer cancel()

	creds, err := m.OpenSecrets(ctx)
	if err != nil {
		return source.Connection{}, err
	}

	acct, err := m.ByKey(ctx, key)
	if err != nil {
		return source.Connection{}, err
	}

	relinked, err := RecordAgain(ctx, m.db, creds, &acct, &found)
	if err != nil {
		return source.Connection{}, err
	}

	return m.Enlist(ctx, creds, &relinked), nil
}

// kind returns the kind of the sources named kind.
//
// Parameters:
//   - kind: the kind's name, such as [KindSubsonic].
//
// Returns:
//   - Kind: the kind.
//   - error: [ErrUnknownKind] for a kind the manager was not given.
//
//nolint:ireturn // The manager holds each kind by the Kind contract.
func (m *Manager) kind(kind string) (Kind, error) {
	signer, ok := m.connector.kinds[kind]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownKind, kind)
	}

	return signer, nil
}

// signIn signs in to a source of kind with method, taking the sign-in's only step.
//
// Parameters:
//   - ctx: bounds the sign-in.
//   - kind: the source's kind.
//   - method: the sign-in method.
//   - in: what the user gave.
//   - existing: the source signed in to again, or nil for a new one.
//   - creds: the secrets store with the existing source's credentials, or nil for a new one.
//   - client: the HTTP client.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: [signin.ErrNeedsUser] for a method that asks more of the user, or the sign-in's
//     failure.
func signIn(
	ctx context.Context, kind Kind, method string, in *signin.Inputs, existing *Account, creds secrets.Store,
	client *http.Client,
) (signin.Result, error) {
	flow, err := kind.Begin(ctx, method, in, existing, creds, client)
	if err != nil {
		return signin.Result{}, err //nolint:wrapcheck // The kind's failure says what failed.
	}

	found, err := signin.Finish(ctx, flow)
	if err != nil {
		return signin.Result{}, err //nolint:wrapcheck // The sign-in's failure says what failed.
	}

	return found, nil
}
