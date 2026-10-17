// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Sign-in timing of the servers the user approves gofi on: Jellyfin's Quick Connect and Plex.
const (
	// defaultPoll is how often the sign-in checks for approval.
	defaultPoll = time.Second
	// defaultWait is how long the sign-in waits for approval.
	defaultWait = 5 * time.Minute
)

// errNotApproved is returned when the user did not approve a sign-in in time.
var errNotApproved = errors.New("the sign-in was not approved in time, run the command again")

// askClient asks on the terminal for the client ID and client secret of the user's own app, which
// a SoundCloud source and a YouTube source's Google account sign in through.
//
// Parameters:
//   - ctx: bounds the questions.
//   - opts: the prompt.
//
// Returns:
//   - id: the client ID.
//   - secret: the client secret.
//   - err: the prompt's failure.
//
//nolint:nonamedreturns // Same-type returns need names.
func askClient(ctx context.Context, opts *options) (id, secret secrets.Secret, err error) {
	id, err = opts.Ask("Client ID: ")(ctx)
	if err != nil {
		return secrets.Secret{}, secrets.Secret{}, fmt.Errorf("ask for the client ID: %w", err)
	}

	secret, err = opts.Ask("Client secret: ")(ctx)
	if err != nil {
		return secrets.Secret{}, secrets.Secret{}, fmt.Errorf("ask for the client secret: %w", err)
	}

	return id, secret, nil
}
