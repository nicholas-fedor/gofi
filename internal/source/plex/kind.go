// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
)

// Kind signs in to Plex servers through plex.tv for the accounts manager and the source commands.
// The user approves gofi on plex.tv, which lists it among the account's devices, and gofi never
// receives a password. Then the user chooses one of the account's servers.
type Kind struct {
	// Articles returns the articles names sort without, or is nil for the default list.
	Articles func() catalog.Articles
	// TV is plex.tv's address, such as [tv.DefaultTV].
	TV string
	// Poll is how long the wait for approval sleeps between checks.
	Poll time.Duration
}

// Plex servers are a kind of source the accounts manager signs in to.
var _ accounts.Kind = Kind{}

// Begin starts a plex.tv sign-in as a new client. A sign-in again offers only the server the
// source was added with, and the server in.Text names is the one offered for an add.
//
// Parameters:
//   - _: unused, since nothing is sent before the first step.
//   - method: [signin.MethodCode] or [signin.MethodLink].
//   - in: the name of the server to add under [signin.FieldServer], or none.
//   - existing: the source signed in to again, or nil for a new one.
//   - _: the secrets store, which the sign-in does not read.
//   - client: sends the calls.
//
// Returns:
//   - signin.Flow: the flow.
//   - error: [signin.ErrUnknownMethod], or the random source failure.
//
//nolint:ireturn // A kind hands out the flow of its sign-in.
func (k Kind) Begin(
	_ context.Context, method string, in *signin.Inputs, existing *accounts.Account, _ secrets.Store,
	client *http.Client,
) (signin.Flow, error) {
	machine := ""
	if existing != nil {
		machine = existing.Extra[tv.ExtraMachine]
	}

	flow, err := tv.NewFlow(&tv.FlowOptions{
		Client: client, TV: k.TV, Method: method, Server: in.Text[signin.FieldServer], Machine: machine, Poll: k.Poll,
	})
	if err != nil {
		return nil, err
	}

	return flow, nil
}

// Check asks a Plex server at the account's address about itself with the stored tokens, which
// checks them. A server token plex.tv renews on the way goes to the secrets store.
//
// Parameters:
//   - ctx: bounds the calls.
//   - acct: the account.
//   - stored: the stored credential fields.
//   - creds: the secrets store, which keeps renewed tokens.
//   - client: sends the calls.
//
// Returns:
//   - signin.Result: the account's tokens and details.
//   - error: [accounts.ErrMissingDetails], a bad address, or the call failure, such as
//     [tv.ErrSignedOut].
func (Kind) Check(
	ctx context.Context, acct *accounts.Account, stored map[string]secrets.Secret, creds secrets.Store,
	client *http.Client,
) (signin.Result, error) {
	server, err := newServer(acct, stored, creds, client)
	if err != nil {
		return signin.Result{}, err
	}

	_, err = server.Describe(ctx)
	if err != nil {
		return signin.Result{}, err
	}

	return signin.Result{
		Secrets: stored, Extra: acct.Extra, Name: tv.Name, URL: acct.URL, User: acct.User,
		Software: accounts.KindPlex, Summary: tv.Name, Albums: signin.UnknownCount,
	}, nil
}

// CheckEdit takes every edit of a Plex server, which changes its name alone.
//
// Returns:
//   - error: nil.
func (Kind) CheckEdit(*accounts.Account, *signin.Inputs) error {
	return nil
}

// Connect builds a Plex server from an account's stored credentials, without contacting it, as
// [accounts.Serve] lists it.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - acct: the account.
//   - creds: the secrets store, which keeps renewed tokens.
//   - client: the HTTP client.
//
// Returns:
//   - source.Connection: the server's source, failing with [accounts.ErrMissingDetails], a bad
//     address or a token missing from the store when it could not be built.
func (k Kind) Connect(
	ctx context.Context, acct *accounts.Account, creds secrets.Store, client *http.Client,
) source.Connection {
	build := func(stored map[string]secrets.Secret) (source.Server, error) {
		srv, err := newServer(acct, stored, creds, client)
		if err != nil {
			return nil, err
		}

		if k.Articles != nil {
			srv.articles = k.Articles
		}

		return srv, nil
	}

	return accounts.Serve(ctx, acct, k.Declaration().Label, playlistSorts(), creds, build)
}

// Declaration tells the frontends of Plex servers: a server is named by the user and signs in
// through plex.tv, with a code or a link. An edit renames it, and may link it again.
//
// Returns:
//   - accounts.Declaration: the declaration.
func (k Kind) Declaration() accounts.Declaration {
	return accounts.Declaration{
		Name: accounts.KindPlex, Label: tv.Name, Home: "", DefaultName: "", Methods: k.Methods(),
		EditFields: nil, StoreOnSignIn: false, RenewsOnCheck: false, Renames: true, UserSignsIn: false,
		Relink: true, PlaysVideos: false, UserPosted: false,
	}
}

// Keeps reports that every sign-in keeps credentials in the secrets store.
//
// Parameters:
//   - _: the sign-in method.
//
// Returns:
//   - bool: true.
func (Kind) Keeps(string) bool {
	return true
}

// MethodOf tells no methods of a Plex account apart, since both keep the same tokens.
//
// Returns:
//   - string: "".
func (Kind) MethodOf(*accounts.Account) string {
	return ""
}

// Methods returns the kind's sign-in methods, each with the fields Begin reads for it.
//
// Returns:
//   - []signin.Method: a code entered at plex.tv/link, then a link to open. Each takes the
//     server to add, which the account offers when it is left out.
func (Kind) Methods() []signin.Method {
	return []signin.Method{
		{Name: signin.MethodCode, Label: "Code", Page: tv.LinkPage, Redirect: "", Fields: []signin.Field{
			{
				Name: signin.FieldServer, Label: "Server", Secret: false, Optional: true,
				EditRequired: false, Kept: false,
			},
		}},
		{Name: signin.MethodLink, Label: "Link", Page: "", Redirect: "", Fields: []signin.Field{
			{
				Name: signin.FieldServer, Label: "Server", Secret: false, Optional: true,
				EditRequired: false, Kept: false,
			},
		}},
	}
}

// PlanEdit plans an edit of a Plex server. An edit that asks to sign in again links the server
// again through plex.tv with a code. Any other edit renames it alone.
//
// Parameters:
//   - _: the account.
//   - in: what the edit gives, and whether the user asks it to sign in again.
//
// Returns:
//   - accounts.EditPlan: the plan.
//   - error: nil.
func (Kind) PlanEdit(_ *accounts.Account, in *signin.Inputs) (accounts.EditPlan, error) {
	plan := accounts.EditPlan{SignIn: "", Method: "", Forget: nil}
	if in.SignInAgain {
		plan.SignIn = signin.MethodCode
	}

	return plan, nil
}

// Ready reports a Plex server ready to add, since it needs nothing of this computer.
//
// Returns:
//   - error: nil.
func (Kind) Ready(context.Context) error {
	return nil
}

// Revise returns the account as it is, since an edit of a Plex source changes its name alone.
//
// Parameters:
//   - acct: the account.
//   - _: what the edit gives, which is not read.
//
// Returns:
//   - accounts.Account: the account.
//   - error: nil.
func (Kind) Revise(acct *accounts.Account, _ *signin.Inputs) (accounts.Account, error) {
	return *acct, nil
}

// Summary describes a Plex server by its user and its address.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - string: as [accounts.Account.Summary] words it.
//   - error: nil.
func (Kind) Summary(acct *accounts.Account) (string, error) {
	return acct.Summary(), nil
}
