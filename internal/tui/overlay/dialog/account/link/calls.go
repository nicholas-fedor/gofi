// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package link

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
)

// Linker signs in to the scrobbling services the link dialogs link and stores the sign-ins.
// Its calls run outside the update loop, and the credentials go only to the secrets store.
type Linker interface {
	// Begin starts a sign-in to service with method and what the user gave.
	Begin(ctx context.Context, service, method string, in *signin.Inputs) (signin.Flow, error)
	// Link takes the rest of a sign-in to service, stores it and returns the account's name.
	Link(ctx context.Context, service string, flow signin.Flow) (string, error)
}

// Service is the scrobbling service a link dialog links, with what it declares of itself.
type Service interface {
	// Name names the service, such as "listenbrainz".
	Name() string
	// Methods lists the ways to sign in to the service, with the fields each takes.
	Methods() []signin.Method
}

// linkedMsg delivers the end of a link.
type linkedMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked.
	owner any
	// user is the account linked.
	user string
	// gen is the call's number.
	gen uint64
}

// A link identifies the dialog that asked.
var _ dialog.Outcome = linkedMsg{}

// Target returns what a link dialog's calls reach. The linker signs in to the service and stores
// the sign-in, and the service's methods say which fields are secret and which a link needs. A
// link that succeeded makes the ask that reads the links again. A sign-in that waits for the user, as
// Last.fm's does, starts through the linker and is stored through it once the user allowed gofi.
//
// Parameters:
//   - linker: signs in and stores the sign-in.
//   - linked: the service.
//
// Returns:
//   - *kind.Target: the target.
func Target(linker Linker, linked Service) *kind.Target {
	service := linked.Name()

	return &kind.Target{
		Done:    ask.LinkedMsg{},
		Methods: linked.Methods(),
		Submit: func(ctx context.Context, call kind.Call, in *signin.Inputs) tea.Msg {
			flow, err := linker.Begin(ctx, service, call.Method, in)
			if err != nil {
				return linkedMsg{err: err, owner: call.Owner, user: "", gen: call.Gen}
			}

			user, err := linker.Link(ctx, service, flow)

			return linkedMsg{err: err, owner: call.Owner, user: user, gen: call.Gen}
		},
		Begin: func(ctx context.Context, method string, in *signin.Inputs) (signin.Flow, error) {
			return linker.Begin(ctx, service, method, in)
		},
		Finish: func(ctx context.Context, call kind.Call, flow signin.Flow) tea.Msg {
			user, err := linker.Link(ctx, service, flow)

			return linkedMsg{err: err, owner: call.Owner, user: user, gen: call.Gen}
		},
		Remove: nil,
	}
}

// Call returns the dialog that asked for the link, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m linkedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// End returns the account linked and the link's failure.
//
// Returns:
//   - string: the account, or "" when the link failed.
//   - error: the failure, or nil.
func (m linkedMsg) End() (string, error) {
	return m.user, m.err
}
