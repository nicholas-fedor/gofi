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

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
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

// plexPrompt shows the link the user opens to let gofi use the Plex account, then says gofi waits.
const plexPrompt = "Open this link to let gofi use your Plex account:\n\n  %s\n\nWaiting for approval...\n"

// addPlex signs in to Plex and adds one of the account's servers through [plex.Kind]. The user
// approves the sign-in on plex.tv, which lists gofi among the account's authorized devices, and
// no password reaches gofi. The server is the one --server names, or else the account's only one
// among those [plex.Choices] offers.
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

	in := signin.Inputs{Text: map[string]string{plex.FieldServer: login.Server}, Secrets: nil}
	kind := plex.Kind{
		TV: cmp.Or(login.TV, opts.Overrides.PlexTV, plex.DefaultTV), Poll: cmp.Or(login.Poll, defaultPoll),
	}

	flow, err := kind.Begin(ctx, plex.MethodLink, &in, nil, nil, opts.HTTP)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	steps := terminalSteps{
		prompt:  func(prompt signin.Prompt) string { return fmt.Sprintf(plexPrompt, prompt.URL) },
		several: plex.ErrSeveralServers, wait: login.Wait,
	}

	found, err := steps.take(ctx, out, flow)

	switch {
	case errors.Is(err, plex.ErrLinkExpired):
		return fmt.Errorf("add %s: %w", name, errNotApproved)
	case errors.Is(err, plex.ErrSeveralServers):
		return fmt.Errorf("add %s: %w (name one with --server)", name, err)
	case err != nil:
		return fmt.Errorf("add %s: %w", name, err)
	default:
	}

	added, err := accounts.Record(ctx, sess.Store, store, accounts.KindPlex, name, &found)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	return output.Line(out, "Added %s (%s at %s).\n", name, found.Summary, added.URL)
}
