// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
)

// Kind signs in to Plex servers through plex.tv for the accounts manager and the source commands.
// The user approves gofi on plex.tv, which lists it among the account's devices, so no password
// reaches gofi, then chooses one of the account's servers.
type Kind struct {
	// TV is plex.tv's address, such as [DefaultTV].
	TV string
	// Poll is how long the wait for approval sleeps between checks.
	Poll time.Duration
}

// linkFlow is a plex.tv sign-in under way. Its first step starts it and hands out the code, its
// second waits for the approval and offers the servers to choose from, and its third reaches the
// chosen server.
type linkFlow struct {
	// client sends the calls.
	client *http.Client
	// start starts the sign-in, with the short code or the long one.
	start func(ctx context.Context, client *http.Client, base, clientID string) (*Link, error)
	// page returns the page the user approves the sign-in on.
	page func(link *Link) string
	// link is the sign-in once its first step started it, or nil.
	link *Link
	// chosen is the server the user chose, or nil.
	chosen *Resource
	// tv is plex.tv's address.
	tv string
	// clientID names gofi among the account's devices.
	clientID string
	// server names the server to offer alone, or "" to offer the account's.
	server string
	// machine identifies the server a sign-in again offers alone, or "" for a new server.
	machine string
	// choices are the servers offered.
	choices []Resource
	// poll is how long the wait sleeps between checks.
	poll time.Duration
	// stage is where the sign-in stands.
	stage linkStage
}

// linkStage is where a plex.tv sign-in stands.
type linkStage int

// The sign-in methods of a Plex server, the field that names its server, and the name of one.
const (
	// MethodCode signs in with a short code the user enters at [LinkPage].
	MethodCode = "code"
	// MethodLink signs in with a link the user opens to approve gofi.
	MethodLink = "link"
	// FieldServer is the name of the server to add, given as text, or "" to offer the account's.
	FieldServer = "server"
	// Name names Plex servers: on the first run's button and in the add source menu, and as the
	// name of a server added.
	Name = "Plex"
)

// The stages of a plex.tv sign-in.
const (
	// stageStart starts the sign-in.
	stageStart linkStage = iota + 1
	// stageWait waits for the approval.
	stageWait
	// stageReach reaches the chosen server.
	stageReach
	// stageDone has handed out the result.
	stageDone
)

// ErrServerGone is returned when the server of a Plex source is no longer on the account the
// user signed in with.
var ErrServerGone = errors.New("the Plex server is not on this account")

var (
	// Plex servers are a kind of source the accounts manager signs in to.
	_ accounts.Kind = Kind{}
	// A plex.tv sign-in is a flow of three steps.
	_ signin.Flow = (*linkFlow)(nil)
)

// Begin starts a plex.tv sign-in as a new client. A sign-in again offers only the server the
// source was added with, and the server in.Text names is the one offered for an add.
//
// Parameters:
//   - _: unused, since nothing is sent before the first step.
//   - method: [MethodCode] or [MethodLink].
//   - in: the name of the server to add under [FieldServer], or none.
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
	var (
		start func(ctx context.Context, client *http.Client, base, clientID string) (*Link, error)
		page  func(link *Link) string
	)

	switch method {
	case MethodCode:
		start, page = StartLink, func(*Link) string { return LinkPage }
	case MethodLink:
		start, page = StartAuth, (*Link).AuthURL
	default:
		return nil, fmt.Errorf("%w: %q", signin.ErrUnknownMethod, method)
	}

	clientID, err := accounts.NewDeviceID()
	if err != nil {
		return nil, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	machine := ""
	if existing != nil {
		machine = existing.Extra[ExtraMachine]
	}

	return &linkFlow{
		client: client, start: start, page: page, link: nil, chosen: nil, tv: k.TV, clientID: clientID,
		server: in.Text[FieldServer], machine: machine, choices: nil, poll: k.Poll, stage: stageStart,
	}, nil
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
//     [ErrSignedOut].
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
		Secrets: stored, Extra: acct.Extra, Name: Name, URL: acct.URL, User: acct.User,
		Software: accounts.KindPlex, Summary: Name, Albums: signin.UnknownCount,
	}, nil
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
//     address or a token the store does not hold when it could not be built.
func (Kind) Connect(
	ctx context.Context, acct *accounts.Account, creds secrets.Store, client *http.Client,
) source.Connection {
	return accounts.Serve(ctx, acct, creds, func(stored map[string]secrets.Secret) (source.Server, error) {
		return newServer(acct, stored, creds, client)
	})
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

// Methods returns the kind's sign-in methods, each with the fields Begin reads for it.
//
// Returns:
//   - []signin.Method: a code entered at plex.tv/link, then a link to open, each with the server
//     to add, which the account offers when it is left out.
func (Kind) Methods() []signin.Method {
	return []signin.Method{
		{Name: MethodCode, Label: "Code", Fields: []signin.Field{
			{Name: FieldServer, Label: "Server", Secret: false, Optional: true},
		}},
		{Name: MethodLink, Label: "Link", Fields: []signin.Field{
			{Name: FieldServer, Label: "Server", Secret: false, Optional: true},
		}},
	}
}

// Revise returns the account as it is, since an edit of a Plex source changes its name alone.
//
// Parameters:
//   - acct: the account.
//   - _: what the edit gives, which names nothing to change.
//
// Returns:
//   - accounts.Account: the account.
//   - error: nil.
func (Kind) Revise(acct *accounts.Account, _ *signin.Inputs) (accounts.Account, error) {
	return *acct, nil
}

// Close drops the account token, which only the sign-in holds.
//
// Returns:
//   - error: nil.
func (f *linkFlow) Close() error {
	if f.link != nil {
		f.link.Forget()
	}

	return nil
}

// Next takes the sign-in's next step: the first starts it and hands out the code, the second
// waits for the approval, checking once every poll, and offers the servers to choose from, and
// the third reaches the server chosen.
//
// Parameters:
//   - ctx: bounds the step, or the wait, which also ends when the code expires.
//
// Returns:
//   - signin.Step: [signin.Prompt] with the code, [signin.Choose] with the servers' names, then
//     [signin.Done] with what the sign-in found.
//   - error: [ErrLinkExpired], [ErrNoServer], [ErrServerGone], [ErrUnreachable], the call
//     failure, [signin.ErrNeedsUser] before a server was chosen, or [signin.ErrFlowDone] once the
//     result was handed out.
//
//nolint:ireturn // A flow hands out the steps of every type.
func (f *linkFlow) Next(ctx context.Context) (signin.Step, error) {
	switch f.stage {
	case stageStart:
		return f.begin(ctx)
	case stageWait:
		return f.wait(ctx)
	case stageReach:
		return f.reach(ctx)
	default:
		return nil, signin.ErrFlowDone
	}
}

// begin starts the sign-in and hands out its code.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - signin.Step: [signin.Prompt] with the code, the page to approve it on, and how long it
//     stays valid.
//   - error: the call failure.
//
//nolint:ireturn // A flow hands out the steps of every type.
func (f *linkFlow) begin(ctx context.Context) (signin.Step, error) {
	link, err := f.start(ctx, f.client, f.tv, f.clientID)
	if err != nil {
		return nil, err
	}

	f.link, f.stage = link, stageWait

	return signin.Prompt{
		Listening: nil, Paste: nil, Code: link.Code(), URL: f.page(link), Redirect: "", Expires: link.ExpiresIn(),
	}, nil
}

// offer returns the servers to offer: the one the source was added with, the one the sign-in
// names, or the account's [Choices].
//
// Parameters:
//   - servers: the account's servers.
//
// Returns:
//   - []Resource: the servers to offer, at least one.
//   - error: [ErrServerGone], or [ErrNoServer] for an account with none or none of the name.
func (f *linkFlow) offer(servers []Resource) ([]Resource, error) {
	switch {
	case f.machine != "":
		index := slices.IndexFunc(servers, func(server Resource) bool { return server.ClientIdentifier == f.machine })
		if index < 0 {
			return nil, ErrServerGone
		}

		return servers[index : index+1], nil
	case f.server != "":
		server, err := Choose(servers, f.server)
		if err != nil {
			return nil, err
		}

		return []Resource{server}, nil
	default:
		choices := Choices(servers)
		if len(choices) == 0 {
			return nil, ErrNoServer
		}

		return choices, nil
	}
}

// pick records the server the user chose.
//
// Parameters:
//   - index: the server's place among the servers offered.
//
// Returns:
//   - error: [signin.ErrNoChoice] for a place outside them.
func (f *linkFlow) pick(index int) error {
	if index < 0 || index >= len(f.choices) {
		return fmt.Errorf("%w: %d", signin.ErrNoChoice, index)
	}

	f.chosen = &f.choices[index]

	return nil
}

// reach reaches the chosen server and hands out what the sign-in found, then drops the account
// token.
//
// Parameters:
//   - ctx: bounds the checks.
//
// Returns:
//   - signin.Step: [signin.Done] with the server's address, its token and the account's.
//   - error: [signin.ErrNeedsUser] before a server was chosen, [ErrNotLinked], or
//     [ErrUnreachable].
//
//nolint:ireturn // A flow hands out the steps of every type.
func (f *linkFlow) reach(ctx context.Context) (signin.Step, error) {
	if f.chosen == nil {
		return nil, signin.ErrNeedsUser
	}

	acct, fields, err := f.link.reach(ctx, f.chosen)
	if err != nil {
		return nil, err
	}

	f.stage = stageDone
	f.link.Forget()

	return signin.Done{Result: signin.Result{
		Secrets: fields, Extra: acct.Extra, Name: Name, URL: acct.URL, User: acct.User,
		Software: accounts.KindPlex, Summary: "Plex server " + f.chosen.Name, Albums: signin.UnknownCount,
	}}, nil
}

// wait waits for the approval and offers the servers to choose from: the one the source was
// added with, the one the sign-in names, or the account's own, or every one when it owns none.
//
// Parameters:
//   - ctx: bounds the wait and the call.
//
// Returns:
//   - signin.Step: [signin.Choose] with the servers' names.
//   - error: [ErrLinkExpired], [ErrNoServer], [ErrServerGone], or the call failure.
//
//nolint:ireturn // A flow hands out the steps of every type.
func (f *linkFlow) wait(ctx context.Context) (signin.Step, error) {
	err := f.link.Wait(ctx, f.poll)
	if err != nil {
		return nil, err
	}

	servers, err := f.link.Servers(ctx)
	if err != nil {
		return nil, err
	}

	choices, err := f.offer(servers)
	if err != nil {
		return nil, err
	}

	names := make([]string, 0, len(choices))
	for i := range choices {
		names = append(names, choices[i].Name)
	}

	f.choices, f.stage = choices, stageReach

	return signin.Choose{Pick: f.pick, Options: names}, nil
}
