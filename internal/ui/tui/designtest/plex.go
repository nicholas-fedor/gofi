// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	plexkind "github.com/nicholas-fedor/gofi/internal/source/kinds/plex"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
	"github.com/nicholas-fedor/gofi/internal/source/plex/plextest"
)

// Plex is a manager of Plex servers whose adds and renames answer from memory. Its sign-ins show
// the fake plex.tv's code and offer Choices once approved. A held wait lasts until its context
// ends.
type Plex struct {
	// Err fails every wait when set.
	Err error
	// Choices are the servers the waits offer.
	Choices []plex.Resource
	// Calls records each call as its name followed by the key or the server.
	Calls []string
	// Conn is what the adds return.
	Conn source.Connection
	// mu guards Calls.
	mu sync.Mutex
	// Hold makes the waits for approval last until their context ends.
	Hold bool
}

// plexFlow is a sign-in of the fake: the code, the servers offered, then the one chosen.
type plexFlow struct {
	// fake holds the wait while held, and offers its Choices.
	fake *Plex
	// chosen is the server chosen, or nil.
	chosen *plex.Resource
	// prompted reports whether the code was handed out.
	prompted bool
	// offered reports whether the servers were offered.
	offered bool
}

// The Link Plex board's code.
const (
	// BoardPlexLeft is how long the Link Plex board's code has left.
	BoardPlexLeft = 14*time.Minute + 32*time.Second
)

// NewPlex returns a manager of Plex servers whose account has the one server Den.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Plex: the manager.
func NewPlex(t *testing.T) *Plex {
	t.Helper()

	var den plex.Resource

	den.Name = plextest.ServerName

	return &Plex{
		Err: nil, Conn: PlexConn(), Choices: []plex.Resource{den}, Calls: nil, Hold: false, mu: sync.Mutex{},
	}
}

// PlexConn returns the connection of the Plex server the fakes add.
//
// Returns:
//   - source.Connection: the connection.
func PlexConn() source.Connection {
	return ServerConn(accounts.KindPlex+":6", "Plex", accounts.KindPlex)
}

// Add finishes the sign-in and records the server chosen. It returns Conn.
//
// Parameters:
//   - ctx: bounds the sign-in.
//   - flow: the sign-in Begin started.
//
// Returns:
//   - source.Connection: Conn.
//   - signin.Result: an empty result.
//   - error: the flow's failure.
func (f *Plex) Add(ctx context.Context, _ string, flow signin.Flow) (source.Connection, signin.Result, error) {
	_, err := signin.Finish(ctx, flow)
	if err != nil {
		return source.Connection{}, signin.Result{}, err //nolint:wrapcheck // The fake hands back the flow's failure.
	}

	if chosen, ok := flow.(*plexFlow); ok && chosen.chosen != nil {
		f.record("add " + chosen.chosen.Name)
	}

	return f.Conn, signin.Result{}, nil
}

// Begin records the start and starts a sign-in.
//
// Returns:
//   - signin.Flow: the sign-in.
//   - error: nil.
//
//nolint:ireturn // The fake hands out the flow, as the accounts manager does.
func (f *Plex) Begin(context.Context, string, string, *signin.Inputs) (signin.Flow, error) {
	f.record("start")

	return &plexFlow{fake: f, chosen: nil, prompted: false, offered: false}, nil
}

// BeginAgain records the start and starts a sign-in.
//
// Returns:
//   - signin.Flow: the sign-in.
//   - error: nil.
//
//nolint:ireturn // The fake hands out the flow, as the accounts manager does.
func (f *Plex) BeginAgain(context.Context, string, string, *signin.Inputs) (signin.Flow, error) {
	f.record("start")

	return &plexFlow{fake: f, chosen: nil, prompted: false, offered: false}, nil
}

// Rename records the key and the name and hands back the account under its new name.
//
// Parameters:
//   - key: the source's key.
//   - name: the new name.
//
// Returns:
//   - accounts.Account: the account under name.
//   - error: nil.
func (f *Plex) Rename(_ context.Context, key, name string) (accounts.Account, error) {
	f.record("rename " + key + " " + name)

	var acct accounts.Account

	acct.Kind, acct.Name, acct.InSearch = accounts.KindPlex, name, true

	return acct, nil
}

// SignInAgain finishes the sign-in and records the key. It returns Conn.
//
// Parameters:
//   - ctx: bounds the sign-in.
//   - key: the source's key.
//   - flow: the sign-in BeginAgain started.
//
// Returns:
//   - source.Connection: Conn.
//   - error: the flow's failure.
func (f *Plex) SignInAgain(ctx context.Context, key string, flow signin.Flow) (source.Connection, error) {
	_, err := signin.Finish(ctx, flow)
	if err != nil {
		return source.Connection{}, err //nolint:wrapcheck // The fake hands back the flow's failure.
	}

	f.record("relink " + key)

	return f.Conn, nil
}

// record records a call.
//
// Parameters:
//   - call: the call's record.
func (f *Plex) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.Calls = append(f.Calls, call)
}

// Close does nothing.
//
// Returns:
//   - error: nil.
func (*plexFlow) Close() error {
	return nil
}

// Next hands out the fake plex.tv's code first. Then it records the wait and waits while held. It
// offers the fake's Choices, or fails with its Err. It finishes once a server was chosen.
//
// Parameters:
//   - ctx: ends a held wait.
//
// Returns:
//   - signin.Step: [signin.Prompt], [signin.Choose], then [signin.Done].
//   - error: the end of a held wait, the fake's Err, or [signin.ErrNeedsUser] before a choice.
//
//nolint:ireturn // A flow hands out the steps of every type.
func (p *plexFlow) Next(ctx context.Context) (signin.Step, error) {
	switch {
	case !p.prompted:
		p.prompted = true

		return signin.Prompt{
			Listening: nil, Paste: nil, Code: plextest.LinkCode, URL: plexkind.LinkPage, Redirect: "",
			Expires: plextest.LinkExpiresIn * time.Second,
		}, nil
	case !p.offered:
		p.offered = true

		return p.wait(ctx)
	default:
		if p.chosen == nil {
			return nil, signin.ErrNeedsUser
		}

		return signin.Done{Result: signin.Result{}}, nil
	}
}

// wait records the wait and waits while held. It offers the fake's Choices, or fails with its Err.
//
// Parameters:
//   - ctx: ends a held wait.
//
// Returns:
//   - signin.Step: [signin.Choose] with the servers' names.
//   - error: the end of a held wait, or the fake's Err.
//
//nolint:ireturn // A flow hands out the steps of every type.
func (p *plexFlow) wait(ctx context.Context) (signin.Step, error) {
	p.fake.record("wait")

	if p.fake.Hold {
		<-ctx.Done()

		return nil, ctx.Err() //nolint:wrapcheck // A held wait ends as its context does.
	}

	if p.fake.Err != nil {
		return nil, p.fake.Err
	}

	if len(p.fake.Choices) == 0 {
		return nil, plex.ErrNoServer
	}

	choices := p.fake.Choices
	names := make([]string, 0, len(choices))

	for i := range choices {
		names = append(names, choices[i].Name)
	}

	return signin.Choose{Options: names, Pick: func(index int) error {
		if index < 0 || index >= len(choices) {
			return fmt.Errorf("%w: %d", signin.ErrNoChoice, index)
		}

		p.chosen = &choices[index]

		return nil
	}}, nil
}
