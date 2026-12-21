// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tv

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// Flow is a plex.tv sign-in under way. Its first step starts it and hands out the code, its second
// waits for the approval and offers the servers to choose from, and its third finds the best
// address of the chosen server.
type Flow struct {
	// client sends the calls.
	client *http.Client
	// code is the kind of code the sign-in starts with.
	code codeKind
	// page returns the page the user approves the sign-in on.
	page func(link *pinLink) string
	// link is the sign-in once its first step started it, or nil.
	link *pinLink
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

// FlowOptions are what a plex.tv sign-in needs to start.
type FlowOptions struct {
	// Client sends the calls.
	Client *http.Client
	// TV is plex.tv's address, such as [DefaultTV].
	TV string
	// Method is the sign-in method, which is [signin.MethodCode] or [signin.MethodLink].
	Method string
	// Server names the server to offer alone, or "" to offer the account's.
	Server string
	// Machine identifies the server a sign-in again offers alone, or "" for a new server.
	Machine string
	// Poll is how long the wait for approval sleeps between checks.
	Poll time.Duration
}

// linkStage is where a plex.tv sign-in stands.
type linkStage int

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

// Name names Plex servers on the first run's button and in the add source menu. It is also the name
// of a server added.
const Name = "Plex"

// errServerGone is returned when the account the user signed in with does not hold the server of
// a Plex source.
var errServerGone = errors.New("the Plex server is not on this account")

// A plex.tv sign-in is a flow of three steps.
var _ signin.Flow = (*Flow)(nil)

// NewFlow returns a plex.tv sign-in as a new client, which its first step starts. A code method has
// the user enter a short code at [LinkPage], and a link method has the user open a link.
//
// Parameters:
//   - opts: what the sign-in needs.
//
// Returns:
//   - *Flow: the flow.
//   - error: [signin.ErrUnknownMethod], or the random source failure.
func NewFlow(opts *FlowOptions) (*Flow, error) {
	var (
		code codeKind
		page func(link *pinLink) string
	)

	switch opts.Method {
	case signin.MethodCode:
		code, page = shortCode, func(*pinLink) string { return LinkPage }
	case signin.MethodLink:
		code, page = longCode, (*pinLink).authURL
	default:
		return nil, fmt.Errorf("%w: %q", signin.ErrUnknownMethod, opts.Method)
	}

	clientID, err := accounts.NewDeviceID()
	if err != nil {
		return nil, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return &Flow{
		client: opts.Client, code: code, page: page, link: nil, chosen: nil, tv: opts.TV, clientID: clientID,
		server: opts.Server, machine: opts.Machine, choices: nil, poll: opts.Poll, stage: stageStart,
	}, nil
}

// Close drops the account token, which only the sign-in holds.
//
// Returns:
//   - error: nil.
func (f *Flow) Close() error {
	if f.link != nil {
		f.link.forget()
	}

	return nil
}

// Next takes the sign-in's next step, the first of which starts it and hands out the code. The
// second waits for the approval, checking once every poll, and offers the servers to choose from.
// The third finds the best address of the server chosen.
//
// Parameters:
//   - ctx: bounds the step or the wait. The wait also ends when the code expires.
//
// Returns:
//   - signin.Step: [signin.Prompt] with the code, [signin.Choose] with the servers' names, then
//     [signin.Done] with what the sign-in found.
//   - error: an error matching [signin.ErrCodeExpired] for a code that expired, [ErrNoServer], an
//     error for an account without the source's server, [ErrUnreachable], the call failure,
//     [signin.ErrNeedsUser] before a server was chosen, or [signin.ErrFlowDone] once the result
//     was handed out.
//
//nolint:ireturn // A flow hands out the steps of every type.
func (f *Flow) Next(ctx context.Context) (signin.Step, error) {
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
//     is valid.
//   - error: the call failure.
//
//nolint:ireturn // A flow hands out the steps of every type.
func (f *Flow) begin(ctx context.Context) (signin.Step, error) {
	link, err := startLink(ctx, f.client, f.tv, f.clientID, f.code)
	if err != nil {
		return nil, err
	}

	f.link, f.stage = link, stageWait

	return signin.Prompt{
		Listening: nil, Paste: nil, Code: link.code(), URL: f.page(link), Redirect: "", Expires: link.expiresIn(),
	}, nil
}

// offer returns the servers to offer. That is the one the source was added with, or else the one
// the sign-in names. Otherwise it is the account's own servers, or every server when none is the
// account's own.
//
// Parameters:
//   - servers: the account's servers.
//
// Returns:
//   - []Resource: the servers to offer, at least one.
//   - error: an error for an account without the source's server, or [ErrNoServer] for an account
//     with none or none of the name.
func (f *Flow) offer(servers []Resource) ([]Resource, error) {
	switch {
	case f.machine != "":
		index := slices.IndexFunc(servers, func(server Resource) bool { return server.ClientIdentifier == f.machine })
		if index < 0 {
			return nil, errServerGone
		}

		return servers[index : index+1], nil
	case f.server != "":
		server, err := choose(servers, f.server)
		if err != nil {
			return nil, err
		}

		return []Resource{server}, nil
	default:
		choices := offerable(servers)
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
func (f *Flow) pick(index int) error {
	if index < 0 || index >= len(f.choices) {
		return fmt.Errorf("%w: %d", signin.ErrNoChoice, index)
	}

	f.chosen = &f.choices[index]

	return nil
}

// reach reaches the chosen server, hands out what the sign-in found, and drops the account token.
//
// Parameters:
//   - ctx: bounds the checks.
//
// Returns:
//   - signin.Step: [signin.Done] with the server's address, its token, and the account's.
//   - error: [signin.ErrNeedsUser] before a server was chosen, an error when the sign-in was not
//     approved, or [ErrUnreachable].
//
//nolint:ireturn // A flow hands out the steps of every type.
func (f *Flow) reach(ctx context.Context) (signin.Step, error) {
	if f.chosen == nil {
		return nil, signin.ErrNeedsUser
	}

	acct, fields, err := f.link.reach(ctx, f.chosen)
	if err != nil {
		return nil, err
	}

	f.stage = stageDone
	f.link.forget()

	return signin.Done{Result: signin.Result{
		Secrets: fields, Extra: acct.Extra, Name: Name, URL: acct.URL, User: acct.User,
		Software: accounts.KindPlex, Summary: "Plex server " + f.chosen.Name, Albums: signin.UnknownCount,
	}}, nil
}

// wait waits for the approval and offers the servers to choose from. It offers the one the source
// was added with or the one the sign-in names. Otherwise it offers the account's own, or every one
// when none is the account's own.
//
// Parameters:
//   - ctx: bounds the wait and the call.
//
// Returns:
//   - signin.Step: [signin.Choose] with the servers' names.
//   - error: an error matching [signin.ErrCodeExpired] for a code that expired, [ErrNoServer], an
//     error for an account without the source's server, or the call failure.
//
//nolint:ireturn // A flow hands out the steps of every type.
func (f *Flow) wait(ctx context.Context) (signin.Step, error) {
	err := f.link.wait(ctx, f.poll)
	if err != nil {
		return nil, err
	}

	servers, err := f.link.servers(ctx)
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

	return signin.Choose{Several: errSeveralServers, Pick: f.pick, Options: names}, nil
}
