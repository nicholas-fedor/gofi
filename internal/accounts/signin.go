// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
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

// Timing of the sign-ins.
const (
	// SignInPoll is how often a sign-in checks for the user's approval.
	SignInPoll = time.Second
	// finishTimeout bounds the work that follows a sign-in's approval, which a cancel does not stop
	// once the user approved.
	finishTimeout = 2 * time.Minute
)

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

// Finishing returns the context of the work that follows a sign-in's approval, such as adding
// the account it approved. The context is ctx without its cancellation, bounded by two minutes.
// A cancel that lands once the user approved then leaves no half-made account.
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

// SignIn signs in to a source of kind with method, taking the sign-in's only step.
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
func SignIn(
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
