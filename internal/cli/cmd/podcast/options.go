// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"context"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// options holds what the podcast commands reach the outside world through.
type options struct {
	// openSecrets opens the credential store the user chose, for a session the command holds.
	openSecrets func(ctx context.Context, sess *session.Session) (secrets.Store, error)
	// ask asks for a private feed's URL, without echo on a terminal.
	ask secrets.Asker
	// warn receives what a command says besides its result, such as private feeds whose
	// addresses stay in the database.
	warn io.Writer
}

// commandOptions returns the outside world the podcast commands use. The terminal asks for the
// private feed's URL and the secrets file's passphrase, which share its input. The credential
// store is the one the session's settings name. When the secrets file keeps the credentials, the
// store opens asking for the passphrase on that terminal. The error stream takes the warnings.
//
// Parameters:
//   - cmd: the running command, whose error stream shows questions and warnings.
//
// Returns:
//   - *options: the options.
func commandOptions(cmd *cobra.Command) *options {
	ask := secrets.TerminalAsker(os.Stdin, cmd.ErrOrStderr())

	return &options{
		openSecrets: func(ctx context.Context, sess *session.Session) (secrets.Store, error) {
			return secrets.OpenChosen(ctx, sess, sess.Dirs.SecretsFile(), ask)
		},
		ask:  ask,
		warn: cmd.ErrOrStderr(),
	}
}
