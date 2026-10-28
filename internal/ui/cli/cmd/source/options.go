// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"net/http"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
)

// options holds what the source commands reach the outside world through.
type options struct {
	// Secrets opens the credential store the user chose.
	Secrets func(ctx context.Context) (secrets.Store, error)
	// Ask asks for passwords and keys.
	Ask secrets.Asker
	// HTTP sends requests to servers.
	HTTP *http.Client
	// Connector holds the kinds the commands sign in with, and builds the sources source test
	// logs in to.
	Connector accounts.Connector
	// Ytdlp finds the yt-dlp a YouTube source runs, such as findYtdlp.
	Ytdlp func() (Ytdlp, error)
	// YouTube builds the source of a YouTube account, such as connectYouTube does, with the
	// secrets store for a Google account, or nil.
	YouTube func(ctx context.Context, creds secrets.Store, acct *accounts.Account) (YouTube, error)
	// Wait is how long a sign-in waits for the user's approval, or 0 for the time each sign-in
	// takes by default.
	Wait time.Duration
}

// newOptions returns the outside world the source commands use: the terminal for questions,
// the credential store the settings name, an HTTP client, the yt-dlp a YouTube source runs, and
// the kinds the commands sign in with.
//
// Parameters:
//   - cmd: the running command, whose error stream shows questions.
//   - sess: the session.
//   - connector: the kinds.
//
// Returns:
//   - *options: the options.
func newOptions(cmd *cobra.Command, sess *session.Session, connector accounts.Connector) *options {
	ask := secrets.TerminalAsker(os.Stdin, cmd.ErrOrStderr())
	client := httpx.NewClient()
	over := e2eenv.Read()

	return &options{
		Secrets: openSecrets(sess, ask), Ask: ask, HTTP: client, Ytdlp: findYtdlp,
		YouTube: connectYouTube(client, youtubeEndpoints(over)), Connector: connector, Wait: 0,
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
