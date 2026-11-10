// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"context"
	"errors"
	"io"
	"os"
	"sync"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/cli/owner"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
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

// errSomeFailed is returned when some of the feeds a command fetched failed, after the command
// reported each.
var errSomeFailed = errors.New("some feeds failed")

// withPodcasts runs fn with the podcasts of a data directory. While gofi runs, they are the
// running gofi's, which refuse a private feed since its address never crosses gofi's socket.
// Otherwise they are those of a session of the command's own. That session's library keeps the
// private feeds' addresses in the secrets store. It has moved there those the database still
// holds. A move that fails is reported as a warning, and the command goes on.
//
// Parameters:
//   - ctx: bounds connecting, opening and fn.
//   - dataDir: the data directory override, or "" for the default.
//   - opts: opens the secrets store for a session of the command's own.
//   - fn: the command.
//
// Returns:
//   - error: the failures of fn and of closing what it ran with, joined, or the connect or open
//     failure.
func withPodcasts(
	ctx context.Context, dataDir string, opts *options, fn func(ctx context.Context, svc podcasts.Service) error,
) error {
	return owner.Through(ctx, dataDir, //nolint:wrapcheck // The command names itself.
		func(client *ipc.Client) podcasts.Service { return podcasts.Remote{Client: client} },
		func(ctx context.Context, sess *session.Session) podcasts.Service {
			lib := podcasts.NewLibrary(sess.Store, httpx.NewClient())
			useSession(ctx, sess, opts, lib)

			return lib
		},
		fn,
	)
}

// useSession readies the podcasts of a session the command holds. The library opens the secrets
// store once, when a private feed needs it. It moves the private feed addresses the database
// still holds into the store. A move that fails is reported to the warnings with the count of
// podcasts it leaves, and the command goes on.
//
// Parameters:
//   - ctx: bounds the move.
//   - sess: the session.
//   - opts: opens the secrets store, and receives the warnings.
//   - lib: the library of the session's database.
func useSession(ctx context.Context, sess *session.Session, opts *options, lib *podcasts.Library) {
	open := sync.OnceValues(func() (secrets.Store, error) { return opts.openSecrets(ctx, sess) })

	lib.UseSecrets(func(context.Context) (secrets.Store, error) { return open() })

	sealed, err := lib.Seal(ctx)
	if err == nil || opts.warn == nil {
		return
	}

	if sealed.Left > 0 {
		//nolint:errcheck // A warning that cannot be written has nowhere else to go.
		_ = output.Line(opts.warn, "%d private podcast feeds stay in the database: %v\n", sealed.Left, err)

		return
	}

	//nolint:errcheck // A warning that cannot be written has nowhere else to go.
	_ = output.Line(opts.warn,
		"The private podcast feeds moved to the secrets store, but the database was not rewritten: %v\n", err)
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
