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
	// again, whose credentials are in the secrets store.
	Begin(
		ctx context.Context, method string, in *signin.Inputs, existing *Account, creds secrets.Store,
		client *http.Client,
	) (signin.Flow, error)
	// Connect builds the source of an account and the player that plays it from its stored
	// credentials, without contacting the service.
	//
	// The secrets store keeps the tokens a service renews. A source that cannot be built comes back
	// with its Err set, listings that fail with it, and the zero Player.
	Connect(ctx context.Context, acct *Account, creds secrets.Store, client *http.Client) source.Connection
	// Keeps reports whether a sign-in with method keeps credentials in the secrets store.
	Keeps(method string) bool
	// Methods returns the kind's sign-in methods, each with the fields Begin reads for it, in the
	// order a form offers them.
	Methods() []signin.Method
	// Revise returns the account as an edit that gives no new credential leaves it, such as at a
	// new address, checking what the edit gives without contacting anything.
	Revise(acct *Account, in *signin.Inputs) (Account, error)
	// Check signs in with an account's stored credentials, at its address and as its user. The
	// secrets store keeps the tokens a service renews on the way.
	Check(
		ctx context.Context, acct *Account, stored map[string]secrets.Secret, creds secrets.Store,
		client *http.Client,
	) (signin.Result, error)
	// Declaration tells the frontends the kind's names, its sign-in methods, and the rules its add
	// and edit follow.
	Declaration() Declaration
	// MethodOf returns the sign-in method an account's stored credential fields belong to, or ""
	// for a kind whose edit does not tell its methods apart.
	MethodOf(acct *Account) string
	// Summary describes how a source signs in, such as nick at https://music.example.
	Summary(acct *Account) (string, error)
	// CheckEdit refuses what an edit gives that the kind cannot take, before anything is asked,
	// such as a new user without a new sign-in for a server whose credentials belong to its user.
	CheckEdit(acct *Account, in *signin.Inputs) error
	// PlanEdit plans an edit of a source. The plan has the sign-in it takes again, the method it
	// revises the source with, and the credentials it forgets.
	PlanEdit(acct *Account, in *signin.Inputs) (EditPlan, error)
	// SameLibrary reports whether an account still gives the same library to the same user after an
	// edit or a new sign-in. What gofi kept from the source before, such as a play that waits for the
	// server, then still belongs to it. When the account does not say, it reports true.
	SameLibrary(before, after *Account) bool
}

// Timing of the sign-ins.
const (
	// SignInPoll is how often a sign-in checks for the user's approval.
	SignInPoll = time.Second
	// finishTimeout bounds the work that follows a sign-in's approval, which a cancel does not stop
	// once the user approved.
	finishTimeout = 2 * time.Minute
)

// RecordAgain stores the account's credentials, address, user, and details from a sign-in to the
// account again.
//
// The account keeps its ID and name, so the queue's songs of the source still play. Stored
// credential fields the sign-in no longer uses are deleted. When the account cannot be updated, the
// secrets store gets back what it held.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the store.
//   - creds: the secrets store.
//   - kind: the account's kind.
//   - acct: the account.
//   - found: what the sign-in found.
//
// Returns:
//   - Account: the account as stored.
//   - error: [ErrBadURL], [ErrNoAccount], or the secrets or database failure. An address that
//     holds credentials or a query fails with an error of its own.
func RecordAgain(
	ctx context.Context, db *store.Store, creds secrets.Store, kind Kind, acct *Account, found *signin.Result,
) (Account, error) {
	again := *acct

	again.URL, again.User, again.Extra = found.URL, found.User, found.Extra
	again.Since = librarySince(kind, acct, &again)

	return relink(ctx, db, creds, &again, found.Secrets)
}

// Finishing returns the context of the work that follows a sign-in's approval, such as adding the
// account it approved. The context is ctx without its cancellation, bounded by two minutes. A
// cancel that lands once the user approved then leaves no half-made account.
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

// SameDetail reports whether a detail of an account that identifies its user or its server is the same after an
// edit or a new sign-in, for [Kind.SameLibrary].
//
// Parameters:
//   - before: the account before.
//   - after: the account after.
//   - name: the detail's name in the account's Extra.
//
// Returns:
//   - bool: whether the detail is the same, or is not known for one of the two.
func SameDetail(before, after *Account, name string) bool {
	was, is := before.Extra[name], after.Extra[name]

	return was == "" || is == "" || was == is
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
