// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
)

// PlexLogin is how a Plex source signs in.
type PlexLogin struct {
	// Server names the server to add when the account has several, or "".
	Server string
	// TV is plex.tv's address, or "" for [plex.TVBase].
	TV string
	// Poll is how often to check for approval, or 0 for a second.
	Poll time.Duration
	// Wait is how long to wait for approval, or 0 for five minutes.
	Wait time.Duration
}

// Sign-in timing.
const (
	// defaultPoll is how often the sign-in checks for approval.
	defaultPoll = time.Second
	// defaultWait is how long the sign-in waits for approval.
	defaultWait = 5 * time.Minute
)

var (
	// ErrNoPlexServer is returned when the account has no server gofi can use.
	ErrNoPlexServer = errors.New("the Plex account has no server")
	// ErrChooseServer is returned when the account has several servers and none was named.
	ErrChooseServer = errors.New("the Plex account has several servers, name one with --server")
	// ErrNotApproved is returned when the user did not approve the sign-in in time.
	ErrNotApproved = errors.New("the sign-in was not approved in time, run the command again")
)

// AddPlex signs in to Plex and adds one of the account's servers through [remote.PlexLink]. The
// user approves the sign-in on plex.tv, which lists gofi among the account's authorized devices,
// and no password reaches gofi.
//
// Parameters:
//   - ctx: bounds the sign-in and the writes.
//   - out: where the link and the result are written.
//   - sess: the session.
//   - name: the source name.
//   - login: the server to choose, and plex.tv's address and timing.
//   - opts: the secrets store and the HTTP client.
//
// Returns:
//   - error: [accounts.ErrBadName] or [accounts.ErrReservedName] before the sign-in starts,
//     [ErrNotApproved], [ErrNoPlexServer], [ErrChooseServer], [plex.ErrUnreachable], or the
//     failure.
func AddPlex(
	ctx context.Context, out io.Writer, sess *session.Session, name string, login PlexLogin, opts *Options,
) error {
	err := accounts.CheckName(name)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	clientID, err := accounts.NewDeviceID()
	if err != nil {
		return err //nolint:wrapcheck // remote errors already say what failed.
	}

	link, err := signIn(ctx, out, clientID, &login, opts)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	defer link.Forget()

	server, err := chooseServer(ctx, link, &login)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	added, err := link.Add(ctx, sess.Store, store, name, &server)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	return write(out, "Added %s (Plex server %s at %s).\n", name, server.Name, added.URL)
}

// signIn shows the user the approval link and waits for approval.
//
// Parameters:
//   - ctx: bounds the wait.
//   - out: where the link is written.
//   - clientID: the client identifier, which names gofi among the account's devices.
//   - login: plex.tv's address and the timing.
//   - opts: the HTTP client.
//
// Returns:
//   - *remote.PlexLink: the approved sign-in, which holds the account token.
//   - error: [ErrNotApproved], or the call failure.
func signIn(
	ctx context.Context, out io.Writer, clientID string, login *PlexLogin, opts *Options,
) (*remote.PlexLink, error) {
	link, err := remote.StartPlexAuth(ctx, opts.HTTP, cmp.Or(login.TV, plex.TVBase()), clientID)
	if err != nil {
		return nil, err //nolint:wrapcheck // remote errors already say what failed.
	}

	err = write(out, "Open this link to let gofi use your Plex account:\n\n  %s\n\nWaiting for approval...\n",
		link.AuthURL())
	if err != nil {
		return nil, err
	}

	waitCtx, cancel := context.WithTimeout(ctx, cmp.Or(login.Wait, defaultWait))
	defer cancel()

	err = link.Wait(waitCtx, cmp.Or(login.Poll, defaultPoll))

	switch {
	case err == nil:
		return link, nil
	case ctx.Err() == nil && waitCtx.Err() != nil, errors.Is(err, remote.ErrLinkExpired):
		return nil, ErrNotApproved
	default:
		return nil, err //nolint:wrapcheck // remote errors already say what failed.
	}
}

// chooseServer picks the account's server: the one named, or the only one.
//
// Parameters:
//   - ctx: bounds the call.
//   - link: the approved sign-in.
//   - login: the server name, if any.
//
// Returns:
//   - plex.Resource: the server.
//   - error: [ErrNoPlexServer], [ErrChooseServer], or the call failure.
func chooseServer(ctx context.Context, link *remote.PlexLink, login *PlexLogin) (plex.Resource, error) {
	servers, err := link.Servers(ctx)
	if err != nil {
		return plex.Resource{}, err //nolint:wrapcheck // remote errors already say what failed.
	}

	names := make([]string, 0, len(servers))
	for _, server := range servers {
		names = append(names, server.Name)
	}

	index := slices.IndexFunc(servers, func(server plex.Resource) bool {
		return strings.EqualFold(server.Name, login.Server)
	})

	switch {
	case len(servers) == 0:
		return plex.Resource{}, ErrNoPlexServer
	case login.Server == "" && len(servers) == 1:
		index = 0
	case login.Server == "":
		return plex.Resource{}, fmt.Errorf("%w: %s", ErrChooseServer, strings.Join(names, ", "))
	case index < 0:
		return plex.Resource{}, fmt.Errorf("%w %q: the servers are %s", ErrNoPlexServer, login.Server,
			strings.Join(names, ", "))
	default:
		// The named server.
	}

	return servers[index], nil
}
