// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"context"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
)

// withPodcasts runs fn with the podcasts of a data directory: the running gofi's while one runs,
// which refuse a private feed since its address never crosses gofi's socket, or a session's of
// the command's own otherwise, whose library keeps the private feeds' addresses in the secrets
// store, and has moved there those the database still holds, as [useSession] does.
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
		func(ctx context.Context, client *ipc.Client) error { return fn(ctx, podcasts.Remote{Client: client}) },
		func(ctx context.Context, sess *session.Session) error {
			lib := podcasts.NewLibrary(sess.Store, httpx.NewClient())
			useSession(ctx, sess, opts, lib)

			return fn(ctx, lib)
		},
	)
}

// useSession readies the podcasts of a session the command holds: the library opens the secrets
// store once, when a private feed needs it, and moves the private feed addresses the database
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
