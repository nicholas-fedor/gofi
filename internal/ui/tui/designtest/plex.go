// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/plex/plextest"
)

// Plex is a Plex linker whose sign-ins start against a fake plex.tv and whose adds and renames
// answer from memory. A held wait lasts until its context ends.
type Plex struct {
	// Err fails every wait when set.
	Err error
	// Fake is the fake plex.tv the sign-ins start against.
	Fake *plextest.Fake
	// Choices are what the waits return.
	Choices []plex.Resource
	// Calls records each call, as its name, then the key or the server.
	Calls []string
	// Conn is what the adds and renames return.
	Conn accounts.Connection
	// mu guards Calls.
	mu sync.Mutex
	// Hold makes the waits for approval last until their context ends.
	Hold bool
}

// The Link Plex board's code.
const (
	// BoardPlexLeft is how long the Link Plex board's code has left.
	BoardPlexLeft = 14*time.Minute + 32*time.Second
	// plexID is the account number of the Plex server the fakes add.
	plexID = 6
)

// NewPlex returns a Plex linker over a fake plex.tv whose account has the one server Den.
//
// Parameters:
//   - t: the test, which closes the fake plex.tv as it ends.
//
// Returns:
//   - *Plex: the linker.
func NewPlex(t *testing.T) *Plex {
	t.Helper()

	var den plex.Resource

	den.Name = plextest.ServerName

	return &Plex{
		Err: nil, Fake: plextest.New(t, 0, [2]int{1, 0}), Conn: PlexConn(), Choices: []plex.Resource{den},
		Calls: nil, Hold: false, mu: sync.Mutex{},
	}
}

// PlexConn returns the connection of the Plex server the fakes add.
//
// Returns:
//   - accounts.Connection: the connection.
func PlexConn() accounts.Connection {
	var conn accounts.Connection

	conn.Acct.ID, conn.Acct.Kind = plexID, accounts.KindPlex
	conn.Acct.Name, conn.Acct.Server = "Plex", accounts.KindPlex
	conn.Acct.InSearch = true

	return conn
}

// AddPlex records the server and returns Conn.
//
// Parameters:
//   - server: the server.
//
// Returns:
//   - accounts.Connection: Conn.
//   - error: nil.
func (f *Plex) AddPlex(_ context.Context, _ *plex.Link, server *plex.Resource) (accounts.Connection, error) {
	f.record("add " + server.Name)

	return f.Conn, nil
}

// RelinkPlex records the key and returns Conn.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - accounts.Connection: Conn.
//   - error: nil.
func (f *Plex) RelinkPlex(_ context.Context, key string, _ *plex.Link) (accounts.Connection, error) {
	f.record("relink " + key)

	return f.Conn, nil
}

// RenameSource records the key and the name and returns Conn.
//
// Parameters:
//   - key: the source's key.
//   - name: the new name.
//
// Returns:
//   - accounts.Connection: Conn.
//   - error: nil.
func (f *Plex) RenameSource(_ context.Context, key, name string) (accounts.Connection, error) {
	f.record("rename " + key + " " + name)

	return f.Conn, nil
}

// StartPlex starts a real sign-in against the fake plex.tv.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - *plex.Link: the sign-in.
//   - error: the call failure.
func (f *Plex) StartPlex(ctx context.Context) (*plex.Link, error) {
	f.record("start")

	//nolint:wrapcheck // The fake hands back the client's failure, as the manager does.
	return plex.StartLink(ctx, httpx.NewClient(), f.Fake.URL(), "client-1")
}

// WaitPlex records the call, waits while held, and returns Choices, or Err.
//
// Parameters:
//   - ctx: ends a held wait.
//
// Returns:
//   - []plex.Resource: Choices.
//   - error: Err, or the end of a held wait.
func (f *Plex) WaitPlex(ctx context.Context, _ *plex.Link) ([]plex.Resource, error) {
	f.record("wait")

	if f.Hold {
		<-ctx.Done()

		return nil, ctx.Err() //nolint:wrapcheck // A held wait ends as its context does.
	}

	return f.Choices, f.Err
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
