// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"net/http"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/cli/cmd/source/steps"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Deps is what the source commands get from the composition root: the kinds they sign in with,
// and the yt-dlp a YouTube source runs.
type Deps struct {
	// Kinds are the kinds the commands sign in with, by kind, such as [accounts.KindSubsonic].
	Kinds map[string]accounts.Kind
	// Ytdlp looks for yt-dlp on the PATH and asks it for its version, which source add youtube
	// reports.
	Ytdlp func(ctx context.Context) (string, error)
}

// options holds what the source commands reach the outside world through.
type options struct {
	// Secrets opens the credential store the user chose.
	Secrets func(ctx context.Context) (secrets.Store, error)
	// Ask asks for passwords and keys.
	Ask secrets.Asker
	// HTTP sends requests to servers.
	HTTP *http.Client
	// Kinds are the kinds the commands sign in with, by kind.
	Kinds map[string]accounts.Kind
	// Ytdlp looks for yt-dlp on the PATH and asks it for its version, as [Deps] gives it.
	Ytdlp func(ctx context.Context) (string, error)
	// Wait is how long a sign-in may take, or 0 for as long as each of its prompts allows.
	Wait time.Duration
}

// newOptions returns the outside world the source commands use: the terminal for questions,
// the credential store the settings name, an HTTP client, and what the composition root gives.
//
// Parameters:
//   - cmd: the running command, whose error stream shows questions.
//   - sess: the session.
//   - deps: the kinds and the yt-dlp check.
//
// Returns:
//   - *options: the options.
func newOptions(cmd *cobra.Command, sess *session.Session, deps Deps) *options {
	ask := secrets.TerminalAsker(os.Stdin, cmd.ErrOrStderr())

	return &options{
		Secrets: openSecrets(sess, ask), Ask: ask, HTTP: httpx.NewClient(), Kinds: deps.Kinds,
		Ytdlp: deps.Ytdlp, Wait: 0,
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

// managerFor returns the accounts manager a command adds, edits, tests and removes sources
// through. It lists the sources it changes in a registry of its own, since no player plays them.
// It opens the secrets store once, the first time a change needs it. A source it removes leaves
// the saved queue too.
//
// Parameters:
//   - sess: the session, whose store holds the sources and the saved queue.
//
// Returns:
//   - *manager.Manager: the manager.
func (o *options) managerFor(sess *session.Session) *manager.Manager {
	return manager.New(&manager.Options{
		Registry: source.NewRegistry(),
		Removed: func(ctx context.Context, key string) error {
			return resume.Forget(ctx, sess.Store, key)
		},
		Creds: secrets.NewHolder(nil, o.Secrets, nil), HTTP: o.HTTP, DB: sess.Store, Settings: sess.Settings,
		Kinds: o.Kinds, Copies: nil,
	})
}

// stepOptions returns what the terminal takes a sign-in's steps with.
//
// Returns:
//   - *steps.Options: the prompt and the wait.
func (o *options) stepOptions() *steps.Options {
	return &steps.Options{Ask: o.Ask, Wait: o.Wait}
}
