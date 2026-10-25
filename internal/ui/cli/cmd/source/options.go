// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"net/http"
	"os"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// options holds what the source commands reach the outside world through.
type options struct {
	// Secrets opens the credential store the user chose.
	Secrets func(ctx context.Context) (secrets.Store, error)
	// Ask asks for passwords and keys.
	Ask secrets.Asker
	// HTTP sends requests to servers.
	HTTP *http.Client
	// Connector builds the music servers source test logs in to.
	Connector accounts.Connector
	// Ytdlp finds the yt-dlp a YouTube source runs, such as findYtdlp.
	Ytdlp func() (Ytdlp, error)
	// YouTube builds the source of a YouTube account, such as connectYouTube does, with the
	// secrets store for a Google account, or nil.
	YouTube func(ctx context.Context, creds secrets.Store, acct *accounts.Account) (YouTube, error)
	// Overrides are the fake services a gofi built for the end-to-end tests reaches, and none in
	// any other build.
	Overrides e2eenv.Overrides
}

// newOptions returns the outside world the source commands use: the terminal for questions,
// the credential store the settings name, an HTTP client, and the yt-dlp a YouTube source runs.
// Its connector knows no server kind, since only source test connects to servers, and it sets
// its own.
//
// Parameters:
//   - cmd: the running command, whose error stream shows questions.
//   - sess: the session.
//
// Returns:
//   - *options: the options.
func newOptions(cmd *cobra.Command, sess *session.Session) *options {
	ask := secrets.TerminalAsker(os.Stdin, cmd.ErrOrStderr())
	client := httpx.NewClient()
	over := e2eenv.Read()

	return &options{
		Secrets: openSecrets(sess, ask), Ask: ask, HTTP: client, Ytdlp: findYtdlp,
		YouTube: connectYouTube(client, youtubeEndpoints(over)), Connector: accounts.Connector{}, Overrides: over,
	}
}

// openSecrets returns a function that opens the store the settings name and checks it, so
// commands fail before asking for anything when it is unavailable.
//
// Parameters:
//   - sess: the session with the settings and the data directory.
//   - ask: asks for the secrets file's passphrase.
//
// Returns:
//   - func(context.Context) (secrets.Store, error): opens the store.
func openSecrets(sess *session.Session, ask secrets.Asker) func(ctx context.Context) (secrets.Store, error) {
	return func(ctx context.Context) (secrets.Store, error) {
		return secrets.OpenChosen(ctx, sess, sess.Dirs.SecretsFile(), ask)
	}
}
