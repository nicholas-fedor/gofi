// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// plexLogin is how a Plex source signs in.
type plexLogin struct {
	// Server names the server to add when the account has several, or "".
	Server string
	// TV is plex.tv's address, or "" for [plex.DefaultTV] or the end-to-end fake's.
	TV string
	// Poll is how often to check for approval, or 0 for a second.
	Poll time.Duration
	// Wait is how long to wait for approval, or 0 for five minutes.
	Wait time.Duration
}

// addPlex signs in to Plex and adds one of the account's servers through [plex.Link]. The user
// approves the sign-in on plex.tv, which lists gofi among the account's authorized devices, and
// no password reaches gofi. The server is the one --server names, or the account's only one, as
// [plex.Choose] picks it.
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
//     errNotApproved, [plex.ErrNoServer], [plex.ErrSeveralServers] with how to name one,
//     [plex.ErrUnreachable], or the failure.
func addPlex(
	ctx context.Context, out io.Writer, sess *session.Session, name string, login plexLogin, opts *options,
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
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	link, err := signInPlex(ctx, out, clientID, &login, opts)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	defer link.Forget()

	servers, err := link.Servers(ctx)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	server, err := plex.Choose(servers, login.Server)
	if errors.Is(err, plex.ErrSeveralServers) {
		return fmt.Errorf("add %s: %w (name one with --server)", name, err)
	}

	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	added, err := link.Add(ctx, sess.Store, store, name, &server)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	return output.Line(out, "Added %s (Plex server %s at %s).\n", name, server.Name, added.URL)
}

// signInPlex shows the user the approval link and waits for approval.
//
// Parameters:
//   - ctx: bounds the wait.
//   - out: where the link is written.
//   - clientID: the client identifier, which names gofi among the account's devices.
//   - login: plex.tv's address and the timing.
//   - opts: the HTTP client.
//
// Returns:
//   - *plex.Link: the approved sign-in, which holds the account token.
//   - error: errNotApproved, or the call failure.
func signInPlex(
	ctx context.Context, out io.Writer, clientID string, login *plexLogin, opts *options,
) (*plex.Link, error) {
	link, err := plex.StartAuth(ctx, opts.HTTP, cmp.Or(login.TV, e2eenv.Read().PlexTV, plex.DefaultTV), clientID)
	if err != nil {
		return nil, err //nolint:wrapcheck // plex errors already say what failed.
	}

	err = output.Line(out, "Open this link to let gofi use your Plex account:\n\n  %s\n\nWaiting for approval...\n",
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
	case ctx.Err() == nil && waitCtx.Err() != nil, errors.Is(err, plex.ErrLinkExpired):
		return nil, errNotApproved
	default:
		return nil, err //nolint:wrapcheck // plex errors already say what failed.
	}
}
