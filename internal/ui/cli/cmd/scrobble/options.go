// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"net/http"
	"os"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// options holds what the scrobble commands reach the outside world through.
type options struct {
	// secrets opens the credential store the user chose.
	secrets func(ctx context.Context) (secrets.Store, error)
	// ask asks for the credentials, without echo.
	ask secrets.Asker
	// http sends requests to the services.
	http *http.Client
	// endpoints names the services' API roots, usually [scrobble.DefaultEndpoints].
	endpoints scrobble.Endpoints
	// services are the scrobbling services, on those roots.
	services scrobble.Services
}

// newOptions returns what the scrobble commands reach the secrets store, the terminal and the
// services through.
//
// Parameters:
//   - cmd: the command, whose standard error takes the questions.
//   - sess: the session with the secrets settings.
//
// Returns:
//   - *options: the options.
func newOptions(cmd *cobra.Command, sess *session.Session) *options {
	ask := secrets.TerminalAsker(os.Stdin, cmd.ErrOrStderr())
	over := e2eenv.Read()

	ends := scrobble.DefaultEndpoints().With(over.ListenBrainz, over.Lastfm)

	return &options{
		secrets: func(ctx context.Context) (secrets.Store, error) {
			return secrets.OpenChosen(ctx, sess, sess.Dirs.SecretsFile(), ask)
		},
		ask:       ask,
		http:      httpx.NewClient(),
		endpoints: ends,
		services:  scrobble.Builtin(ends),
	}
}
