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
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
)

// PlexLogin is how a Plex source signs in.
type PlexLogin struct {
	// Server names the server to add when the account has several, or "".
	Server string
	// TV is plex.tv's address, or "" for [plex.DefaultTV].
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

// AddPlex signs in to Plex and adds one of the account's servers. The user approves the
// sign-in on plex.tv, which lists gofi among the account's authorized devices, and no password
// reaches gofi.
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

	clientID, err := newDeviceID()
	if err != nil {
		return err
	}

	tv, err := plex.NewTV(opts.HTTP, cmp.Or(login.TV, plex.DefaultTV), clientID)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	account, err := signIn(ctx, out, tv, &login)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	server, address, err := chooseServer(ctx, tv, account, &login, opts, clientID)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	extra := map[string]string{remote.ExtraPlexClient: clientID, remote.ExtraPlexMachine: server.ClientIdentifier}
	if login.TV != "" {
		extra[remote.ExtraPlexTV] = login.TV
	}

	acct := accounts.Account{
		Added: time.Time{}, Kind: remote.KindPlex, Name: name, URL: address, User: "", Server: remote.KindPlex,
		Extra: extra, Fields: nil, ID: 0, InSearch: true,
	}

	fields := map[string]secrets.Secret{
		remote.FieldPlexToken:   secrets.New(server.AccessToken),
		remote.FieldPlexAccount: account,
	}

	_, err = accounts.Add(ctx, sess.Store, store, &acct, fields)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	return write(out, "Added %s (Plex server %s at %s).\n", name, server.Name, address)
}

// signIn shows the user the approval link and waits for approval.
//
// Parameters:
//   - ctx: bounds the wait.
//   - out: where the link is written.
//   - tv: the plex.tv client.
//   - login: the timing.
//
// Returns:
//   - secrets.Secret: the account token.
//   - error: [ErrNotApproved], or the call failure.
func signIn(ctx context.Context, out io.Writer, tv *plex.TV, login *PlexLogin) (secrets.Secret, error) {
	pin, err := tv.CreatePIN(ctx)
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("start Plex sign-in: %w", err)
	}

	err = write(out, "Open this link to let gofi use your Plex account:\n\n  %s\n\nWaiting for approval...\n",
		tv.AuthURL(pin))
	if err != nil {
		return secrets.Secret{}, err
	}

	waitCtx, cancel := context.WithTimeout(ctx, cmp.Or(login.Wait, defaultWait))
	defer cancel()

	ticker := time.NewTicker(cmp.Or(login.Poll, defaultPoll))
	defer ticker.Stop()

	for {
		account, claimErr := tv.Claim(waitCtx, pin)
		if !errors.Is(claimErr, plex.ErrPending) || waitCtx.Err() != nil {
			return claimResult(ctx, waitCtx, account, claimErr)
		}

		select {
		case <-waitCtx.Done():
			return claimResult(ctx, waitCtx, secrets.Secret{}, plex.ErrPending)
		case <-ticker.C:
		}
	}
}

// claimResult turns the last claim into the sign-in's result. The wait running out, even in
// the middle of a check, means nobody approved in time. The caller's own cancellation passes
// through as it is.
//
// Parameters:
//   - ctx: the caller's context.
//   - waitCtx: the wait's context.
//   - account: the account token, when the claim succeeded.
//   - err: the claim's error.
//
// Returns:
//   - secrets.Secret: the account token.
//   - error: [ErrNotApproved], the caller's cancellation, or the claim failure.
func claimResult(ctx, waitCtx context.Context, account secrets.Secret, err error) (secrets.Secret, error) {
	switch {
	case err == nil:
		return account, nil
	case ctx.Err() != nil:
		return secrets.Secret{}, fmt.Errorf("finish Plex sign-in: %w", ctx.Err())
	case waitCtx.Err() != nil:
		return secrets.Secret{}, ErrNotApproved
	default:
		return secrets.Secret{}, fmt.Errorf("finish Plex sign-in: %w", err)
	}
}

// chooseServer picks the account's server and its best connection.
//
// Parameters:
//   - ctx: bounds the calls.
//   - tv: the plex.tv client.
//   - account: the account token.
//   - login: the server name, if any.
//   - opts: the HTTP client.
//   - clientID: the client identifier.
//
// Returns:
//   - plex.Resource: the server.
//   - string: the connection's address.
//   - error: [ErrNoPlexServer], [ErrChooseServer], [plex.ErrUnreachable], or the call failure.
func chooseServer(
	ctx context.Context, tv *plex.TV, account secrets.Secret, login *PlexLogin, opts *Options, clientID string,
) (plex.Resource, string, error) {
	servers, err := tv.Servers(ctx, account)
	if err != nil {
		return plex.Resource{}, "", fmt.Errorf("list Plex servers: %w", err)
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
		return plex.Resource{}, "", ErrNoPlexServer
	case login.Server == "" && len(servers) == 1:
		index = 0
	case login.Server == "":
		return plex.Resource{}, "", fmt.Errorf("%w: %s", ErrChooseServer, strings.Join(names, ", "))
	case index < 0:
		return plex.Resource{}, "", fmt.Errorf("%w %q: the servers are %s", ErrNoPlexServer, login.Server,
			strings.Join(names, ", "))
	default:
		// The named server.
	}

	address, err := plex.Reach(ctx, opts.HTTP, clientID, &servers[index])
	if err != nil {
		return plex.Resource{}, "", fmt.Errorf("reach %s: %w", servers[index].Name, err)
	}

	return servers[index], address, nil
}
